package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously and records every send; a message whose type name is in lose is lost.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	sends    []any
	lose     func(to string, msg any) bool
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) node(name string) sim.Handler { return n.handlers[slices.Index(n.names, name)] }

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, msg)
	if n.lose != nil && n.lose(to, msg) {
		return
	}
	n.node(to).Receive(from, msg)
}

type timer struct {
	at int64
	fn func()
}

// fakeClock runs timers in time order when told to.
type fakeClock struct {
	now    int64
	timers []timer
}

func (c *fakeClock) Now() int64 { return c.now }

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

func twoEdits(derive bool) Config {
	return Config{Derive: derive, PollMs: 10, AuditMs: 100, Edits: []Edit{
		{At: 5, Key: "i1", Title: "Blue Umbrella"}, {At: 30, Key: "i2", Title: "Red Scarf"},
	}}
}

func setup(cfg Config, lose func(string, any) bool) (*Outcome, *fakeNet, *fakeClock, *fakeMarker) {
	n, c, m := &fakeNet{lose: lose}, &fakeClock{}, &fakeMarker{}
	return Run(n, c, m, cfg), n, c, m
}

func TestAppWritesTheIndexAfterTheDatabaseConfirms(t *testing.T) {
	out, n, c, m := setup(twoEdits(false), nil)
	c.runUntil(100)
	if !out.Consistent() || out.Index["i1"] != "blue umbrella" || out.Index["i2"] != "red scarf" || out.Acked != 2 {
		t.Fatalf("%+v", *out)
	}
	if !slices.Contains(m.tags, "db:edit_stored") || !slices.Contains(m.tags, "index:index_updated") || !slices.Contains(m.tags, "editor:audit") {
		t.Fatalf("marks %v", m.tags)
	}
	if slices.ContainsFunc(n.sends, func(msg any) bool { _, ok := msg.(fetchReq); return ok }) {
		t.Fatal("an index without a log read the log")
	}
}

func TestLostConfirmationLeavesTheIndexBehindForever(t *testing.T) {
	// The database stores the edit but the app never hears back: a crash in the gap between the two writes.
	lose := func(to string, msg any) bool { _, ack := msg.(dbAck); return ack }
	out, _, c, _ := setup(twoEdits(false), lose)
	c.runUntil(1000)
	if out.Consistent() || len(out.Record) != 2 || len(out.Index) != 0 || out.Acked != 0 || out.ConsistentAt != -1 {
		t.Fatalf("%+v", *out)
	}
}

func TestRestartedAppIgnoresAConfirmationForAnEditItForgot(t *testing.T) {
	out, n, c, _ := setup(twoEdits(false), func(to string, msg any) bool { _, ack := msg.(dbAck); return ack })
	c.runUntil(10)
	n.node(appNode).(sim.Restarter).Restart()
	n.node(appNode).Receive(dbNode, dbAck{ID: 1})
	if len(out.Index) != 0 || out.Acked != 0 {
		t.Fatalf("%+v", *out)
	}
}

func TestDerivedIndexIsBuiltFromTheLogAndTheAppNeverWritesIt(t *testing.T) {
	out, n, c, _ := setup(twoEdits(true), nil)
	c.runUntil(100)
	if !out.Consistent() || out.Index["i2"] != "red scarf" {
		t.Fatalf("%+v", *out)
	}
	if slices.ContainsFunc(n.sends, func(msg any) bool { _, ok := msg.(indexWrite); return ok }) {
		t.Fatal("the app wrote the index")
	}
}

func TestDerivedIndexSurvivesLostConfirmations(t *testing.T) {
	lose := func(to string, msg any) bool { _, ack := msg.(dbAck); return ack }
	out, _, c, _ := setup(twoEdits(true), lose)
	c.runUntil(100)
	if !out.Consistent() || len(out.Index) != 2 {
		t.Fatalf("%+v", *out)
	}
}

func TestEmptiedDerivedIndexIsRebuiltFromTheStartOfTheLog(t *testing.T) {
	out, n, c, _ := setup(twoEdits(true), nil)
	c.runUntil(50)
	n.node(indexNode).(sim.Restarter).Restart()
	if out.Consistent() || len(out.Index) != 0 {
		t.Fatalf("not emptied: %+v", *out)
	}
	c.runUntil(100)
	if !out.Consistent() || len(out.Index) != 2 {
		t.Fatalf("not rebuilt: %+v", *out)
	}
}

func TestEmptiedIndexWithoutALogStaysEmpty(t *testing.T) {
	out, n, c, _ := setup(twoEdits(false), nil)
	c.runUntil(50)
	n.node(indexNode).(sim.Restarter).Restart()
	c.runUntil(1000)
	if out.Consistent() || len(out.Index) != 0 {
		t.Fatalf("%+v", *out)
	}
}

func TestPollAsksOnlyForChangesAfterItsOffset(t *testing.T) {
	_, n, c, _ := setup(twoEdits(true), nil)
	c.runUntil(100)
	var from []int
	for _, msg := range n.sends {
		if f, ok := msg.(fetchReq); ok {
			from = append(from, f.From)
		}
	}
	if from[0] != 0 || from[len(from)-1] != 2 || !slices.IsSorted(from) {
		t.Fatalf("offsets %v", from)
	}
}

func TestConsistentRejectsEveryKindOfMismatch(t *testing.T) {
	record := map[string]string{"a": "Blue Umbrella", "b": "Chives"}
	cases := []struct {
		name  string
		index map[string]string
		want  bool
	}{
		{"matches", map[string]string{"a": "blue umbrella", "b": "chives"}, true},
		{"missing entry", map[string]string{"a": "blue umbrella"}, false},
		{"extra entry", map[string]string{"a": "blue umbrella", "b": "chives", "c": "mint"}, false},
		{"stale text", map[string]string{"a": "blue umbrella", "b": "chive"}, false},
		{"not derived (case differs)", map[string]string{"a": "Blue Umbrella", "b": "chives"}, false},
		{"right count, wrong key", map[string]string{"a": "blue umbrella", "z": "chives"}, false},
	}
	for _, c := range cases {
		o := Outcome{Record: record, Index: c.index}
		if o.Consistent() != c.want {
			t.Errorf("%s: Consistent = %v", c.name, !c.want)
		}
	}
}

func TestSimulatedCrashLeavesTheIndexBehindWithoutALogOnlyAndTheLogRepairsIt(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleFaults(), exampleRunMs, 0)
	if without.Consistent() || without.Index["i2"] != "" || without.Record["i2"] != "Red Scarf" {
		t.Fatalf("without: %+v", *without)
	}
	with, _ := Scenario(exampleSeed, exampleConfig(true), exampleFaults(), exampleRunMs, 0)
	if !with.Consistent() || with.Index["i2"] != "red scarf" {
		t.Fatalf("with: %+v", *with)
	}
}

func TestExampleIsTheSameOnEveryRun(t *testing.T) {
	p := pattern{}
	first := p.Example()
	for i := 0; i < 3; i++ {
		if p.Example() != first {
			t.Fatalf("run %d differs", i)
		}
	}
}
