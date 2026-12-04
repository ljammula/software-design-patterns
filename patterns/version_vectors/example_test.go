package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously. While cut is true, messages between the two copies are lost.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	cut      bool
	gossips  int
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	if _, ok := msg.(gossip); ok {
		n.gossips++
		if n.cut {
			return
		}
	}
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

type timer struct {
	at int64
	fn func()
}

// fakeClock runs timers in time order when told to; a node reads the time plus its own skew.
type fakeClock struct {
	now    int64
	skew   map[string]int64
	timers []timer
}

func (c *fakeClock) NodeNow(node string) int64 { return c.now + c.skew[node] }

func (c *fakeClock) After(_ string, ms int64, fn func()) {
	c.timers = append(c.timers, timer{c.now + ms, fn})
}

func (c *fakeClock) runUntil(t int64) {
	for {
		slices.SortStableFunc(c.timers, func(a, b timer) int { return int(a.at - b.at) })
		if len(c.timers) == 0 || c.timers[0].at > t {
			return
		}
		next := c.timers[0]
		c.timers = c.timers[1:]
		c.now = next.at
		next.fn()
	}
}

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

// run wires a config on fakes. The link between the copies starts cut when cut is true and heals at healAt (0 means
// never). skew gives a node's clock offset.
func run(cfg Config, cut bool, skew map[string]int64, healAt int64) (*Outcome, *fakeNet, *fakeMarker) {
	n, c, m := &fakeNet{cut: cut}, &fakeClock{skew: skew}, &fakeMarker{}
	out := Run(n, c, m, cfg)
	if healAt > 0 {
		c.After("test", healAt, func() { n.cut = false })
	}
	c.runUntil(finalAtMs)
	return out, n, m
}

func TestLastWriterWinsKeepsTheLaterStampAndTiesGoToTheHigherName(t *testing.T) {
	a := &lastWriterWins{}
	a.put(copy1, 300, auntMeal)
	if a.merge(stamped{Value: cousinMeal, Stamp: 100, By: copy2}) || a.value != auntMeal {
		t.Fatal("an earlier stamp replaced a later one")
	}
	if !a.merge(stamped{Value: cousinMeal, Stamp: 300, By: copy2}) || a.value != cousinMeal {
		t.Fatal("on a tied stamp the higher copy name should win")
	}
	if a.merge(stamped{Value: auntMeal, Stamp: 300, By: copy1}) {
		t.Fatal("a tied stamp from the lower name replaced the value")
	}
	if got := (&lastWriterWins{}).values(); got != nil {
		t.Fatalf("an empty store holds %v", got)
	}
}

func TestVersionVectorDominance(t *testing.T) {
	cases := []struct {
		a, b Vector
		want bool
	}{
		{Vector{1, 0}, Vector{0, 0}, true},
		{Vector{1, 1}, Vector{1, 0}, true},
		{Vector{1, 0}, Vector{1, 0}, false}, // equal is not dominance
		{Vector{1, 0}, Vector{0, 1}, false}, // concurrent
		{Vector{0, 1}, Vector{1, 0}, false},
		{Vector{0, 0}, Vector{1, 0}, false},
	}
	for _, c := range cases {
		if got := dominates(c.a, c.b); got != c.want {
			t.Errorf("dominates(%v, %v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestConcurrentEditsAreBothKept(t *testing.T) {
	a, b := &versionVectors{self: 0}, &versionVectors{self: 1}
	a.put(copy1, 0, auntMeal)
	b.put(copy2, 0, cousinMeal)
	if !a.merge(b.state()) || !b.merge(a.state()) {
		t.Fatal("merging concurrent edits reported no change")
	}
	if !slices.Equal(a.values(), []string{auntMeal, cousinMeal}) || !slices.Equal(b.values(), a.values()) {
		t.Fatalf("a holds %v, b holds %v", a.values(), b.values())
	}
	if a.merge(b.state()) {
		t.Fatal("merging the same state again reported a change")
	}
}

func TestAnEditThatSawTheOtherReplacesIt(t *testing.T) {
	a, b := &versionVectors{self: 0}, &versionVectors{self: 1}
	a.put(copy1, 0, auntMeal)
	b.merge(a.state())
	b.put(copy2, 0, cousinMeal) // made after b held the aunt's edit
	if !a.merge(b.state()) || !slices.Equal(a.values(), []string{cousinMeal}) {
		t.Fatalf("a holds %v, want only the later edit", a.values())
	}
	if b.merge(a.state()) {
		t.Fatal("a's state is already known to b")
	}
}

func TestAnEditMadeOverSiblingsReplacesBoth(t *testing.T) {
	a, b := &versionVectors{self: 0}, &versionVectors{self: 1}
	a.put(copy1, 0, auntMeal)
	b.put(copy2, 0, cousinMeal)
	a.merge(b.state())
	a.put(copy1, 0, "kids menu") // the user saw both siblings and chose
	b.merge(a.state())
	if !slices.Equal(a.values(), []string{"kids menu"}) || !slices.Equal(b.values(), []string{"kids menu"}) {
		t.Fatalf("a holds %v, b holds %v", a.values(), b.values())
	}
}

func TestAckCarriesWhatTheCopyHeldBeforeTheEdit(t *testing.T) {
	out, _, _ := run(Config{VersionVectors: true, CousinAtMs: 120}, false, nil, 0)
	if len(out.AuntHeld) != 0 || !slices.Equal(out.CousinHeld, []string{auntMeal}) {
		t.Fatalf("aunt held %v, cousin held %v", out.AuntHeld, out.CousinHeld)
	}
}

func TestEditsMadeWhileTheLinkIsCutBecomeSiblingsAfterItHeals(t *testing.T) {
	out, n, m := run(Config{VersionVectors: true, CousinAtMs: 100}, true, nil, 160)
	for i := range out.Final {
		if !slices.Equal(out.Final[i], []string{auntMeal, cousinMeal}) {
			t.Fatalf("copy %d holds %v", i+1, out.Final[i])
		}
	}
	if !out.Conflict() || !out.Settled || !Correct(*out) || n.gossips == 0 || !slices.Contains(m.tags, "r1:merge") {
		t.Fatalf("outcome %+v, tags %v", *out, m.tags)
	}
}

func TestLastWriterWinsDropsTheEarlierStampedEditWithoutAReport(t *testing.T) {
	out, _, _ := run(Config{CousinAtMs: 100}, true, map[string]int64{copy1: 250}, 160)
	if out.Conflict() || !slices.Equal(out.Final[0], []string{auntMeal}) || !slices.Equal(out.Final[1], []string{auntMeal}) {
		t.Fatalf("final %v", out.Final)
	}
	if Correct(*out) {
		t.Fatal("Correct accepted a lost edit")
	}
}

func TestAnEditMadeAfterTheSyncIsNotALossEvenWithoutVectors(t *testing.T) {
	out, _, _ := run(Config{CousinAtMs: 120}, false, nil, 0)
	if !slices.Equal(out.Final[0], []string{cousinMeal}) || !Correct(*out) {
		t.Fatalf("final %v, outcome %+v", out.Final, *out)
	}
}

func TestAFastClockMakesALaterEditLoseWithoutVectors(t *testing.T) {
	out, _, _ := run(Config{CousinAtMs: 120}, false, map[string]int64{copy1: 400}, 0)
	if !slices.Equal(out.Final[1], []string{auntMeal}) || Correct(*out) {
		t.Fatalf("final %v, outcome %+v", out.Final, *out)
	}
}

func TestSimulatedWorldLosesAnEditWithoutVectorsAndKeepsBothWith(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleFaults(), exampleEndMs)
	if Correct(*without) || without.Conflict() || !slices.Equal(without.Final[0], []string{auntMeal}) {
		t.Fatalf("without vectors: %+v", *without)
	}
	with, _ := Scenario(exampleSeed, exampleConfig(true), exampleFaults(), exampleEndMs)
	if !Correct(*with) || !with.Conflict() || !slices.Equal(with.Final[1], []string{auntMeal, cousinMeal}) {
		t.Fatalf("with vectors: %+v", *with)
	}
}
