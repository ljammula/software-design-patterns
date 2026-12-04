package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	wires    []string
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.wires = append(n.wires, msg.(readingMsg).Wire)
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

type timer struct {
	at int64
	fn func()
}

// fakeClock runs timers in time order when told to.
type fakeClock struct{ timers []timer }

func (c *fakeClock) After(_ string, ms int64, fn func()) { c.timers = append(c.timers, timer{ms, fn}) }

func (c *fakeClock) runUntil(t int64) {
	slices.SortStableFunc(c.timers, func(a, b timer) int { return int(a.at - b.at) })
	for _, tm := range c.timers {
		if tm.at <= t {
			tm.fn()
		}
	}
}

type fakeRecorder struct{ tags, results []string }

func (r *fakeRecorder) Mark(node, tag string)       { r.tags = append(r.tags, node+":"+tag) }
func (r *fakeRecorder) Result(node, name, _ string) { r.results = append(r.results, node+":"+name) }

func runFake(cfg Config) (*Outcome, *fakeNet, *fakeRecorder) {
	n, c, r := &fakeNet{}, &fakeClock{}, &fakeRecorder{}
	out := Run(n, c, r, cfg)
	c.runUntil(1000)
	return out, n, r
}

func TestStrictReadersRefuseTheOtherShape(t *testing.T) {
	old, now := encode(1, 3, "m1"), encode(2, 3, "m1")
	if decode(1, false, old) != nil || decode(2, false, now) != nil {
		t.Fatal("a strict reader refused its own release's shape")
	}
	if decode(1, false, now) != errUnknownField {
		t.Error("release 1 accepted a field it does not know")
	}
	if decode(2, false, old) != errMissingField {
		t.Error("release 2 accepted a message without the field it needs")
	}
}

func TestTolerantReadersAcceptBothShapes(t *testing.T) {
	for _, release := range []int{1, 2} {
		for _, wire := range []string{encode(1, 3, "m1"), encode(2, 3, "m1"), "id=1 ppm=2 extra=9"} {
			if err := decode(release, true, wire); err != nil {
				t.Errorf("release %d refused %q: %v", release, wire, err)
			}
		}
	}
}

func TestShapesDifferByOneField(t *testing.T) {
	if encode(1, 7, "m2") != "id=7 ppm=47" || encode(2, 7, "m2") != "id=7 ppm=47 site=district-m2" {
		t.Fatalf("%q %q", encode(1, 7, "m2"), encode(2, 7, "m2"))
	}
}

func TestUniformFleetNeedsNoCompatibility(t *testing.T) {
	cfg := Config{Monitors: 3, Rounds: 2, UpgradeAt: []int64{10, 10, 10}} // all switch before round 1 is sent
	out, _, _ := runFake(cfg)
	if out.Sent != 12 || out.Processed != 12 {
		t.Fatalf("%+v", *out)
	}
}

func TestMixedFleetLosesMessagesWhenStrict(t *testing.T) {
	cfg := Config{Monitors: 3, Rounds: 1, UpgradeAt: []int64{20, 1000, 1000}} // m1 upgrades before round 1 only
	out, n, r := runFake(cfg)
	if out.Sent != 6 || out.Rejected != 4 || out.Processed != 2 {
		t.Fatalf("%+v", *out)
	}
	if len(n.wires) != 6 || !slices.Contains(r.tags, "m1:cross_release") && !slices.Contains(r.tags, "m2:cross_release") && !slices.Contains(r.tags, "m3:cross_release") {
		t.Fatalf("wires %d, tags %v", len(n.wires), r.tags)
	}
	cfg.Tolerant = true
	if out, _, _ = runFake(cfg); out.Processed != out.Sent {
		t.Fatalf("tolerant: %+v", *out)
	}
}

func TestMarksComeOnceInOrder(t *testing.T) {
	cfg := Config{Monitors: 3, Rounds: 3, UpgradeAt: []int64{30, 40, 50}}
	_, _, r := runFake(cfg)
	count := func(suffix string) int {
		n := 0
		for _, tag := range r.tags {
			if len(tag) >= len(suffix) && tag[len(tag)-len(suffix):] == suffix {
				n++
			}
		}
		return n
	}
	if count(":first_upgraded") != 1 || count(":fleet_upgraded") != 1 || count(":cross_release") != 1 {
		t.Fatalf("tags %v", r.tags)
	}
}

func TestSimulatedWorldStrictLosesTolerantKeeps(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false))
	if without.Sent != 24 || without.Rejected != 8 || without.Processed != 16 {
		t.Fatalf("strict: %+v", *without)
	}
	with, _ := Scenario(exampleSeed, exampleConfig(true))
	if with.Sent != 24 || with.Processed != 24 {
		t.Fatalf("tolerant: %+v", *with)
	}
}
