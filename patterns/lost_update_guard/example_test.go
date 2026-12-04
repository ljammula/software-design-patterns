package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously, so a helper's read reaches the board and its reply comes back inside
// the Send call.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	sends    []any
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, msg)
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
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

func oneHelper(adds ...int64) []Helper {
	return []Helper{{Name: "ana", StartAt: 0, ThinkMs: 5, Adds: adds}}
}

func TestAHelperAloneAddsToTheTally(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, Config{Guard: true}, oneHelper(3, 4))
	c.runUntil(100)
	if out.Final != 19 || out.Version != 3 || !slices.Equal(out.Acked, []int64{3, 4}) || out.Retries != 0 {
		t.Fatalf("%+v", *out)
	}
	if !slices.Contains(m.tags, "ana:acknowledged") || slices.Contains(m.tags, "board:conflict") {
		t.Fatalf("marks %v", m.tags)
	}
}

// interleave starts both helpers' reads before either write: both read version 1.
func interleave(cfg Config) (*Outcome, *fakeMarker) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	hs := []Helper{{Name: "ana", StartAt: 0, ThinkMs: 10, Adds: []int64{3}}, {Name: "ben", StartAt: 1, ThinkMs: 10, Adds: []int64{4}}}
	out := Run(n, c, m, cfg, hs)
	c.runUntil(100)
	return out, m
}

func TestWithoutACheckTheSecondWriteReplacesTheFirst(t *testing.T) {
	out, m := interleave(Config{})
	if out.Final != 16 || len(out.Acked) != 2 || out.Expected() != 19 {
		t.Fatalf("%+v", *out)
	}
	if slices.Contains(m.tags, "board:conflict") {
		t.Fatal("a board without a check refused a write")
	}
}

func TestWithACheckTheStaleWriteIsRefusedAndRetried(t *testing.T) {
	out, m := interleave(Config{Guard: true})
	if out.Final != 19 || out.Version != 3 || len(out.Acked) != 2 || out.Retries != 1 {
		t.Fatalf("%+v", *out)
	}
	if !slices.Contains(m.tags, "board:conflict") {
		t.Fatalf("marks %v", m.tags)
	}
}

func TestAHelperGivesUpAfterTooManyRefusals(t *testing.T) {
	// a board that always answers "refused" stands in for endless contention
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := &Outcome{Attempted: 1}
	p := &helper{h: Helper{Name: "ana", ThinkMs: 1, Adds: []int64{3}}, net: n, clock: c, mark: m, out: out}
	n.AddNode("ana", p)
	n.AddNode(dbNode, refuseAll{n})
	p.begin()
	c.runUntil(10000)
	if out.GaveUp != 1 || out.Retries != maxRetries || len(out.Acked) != 0 {
		t.Fatalf("%+v", *out)
	}
}

type refuseAll struct{ n *fakeNet }

func (r refuseAll) Receive(from string, msg any) {
	switch msg.(type) {
	case readReq:
		r.n.Send(dbNode, from, readResp{Tally: 1, Version: 1})
	case writeReq:
		r.n.Send(dbNode, from, writeResp{OK: false, Version: 2})
	}
}

func TestSimulatedWorldLosesAnUpdateWithoutACheckAndKeepsAllWithOne(t *testing.T) {
	without, _ := Scenario(exampleSeed, Config{})
	if without.Final == without.Expected() || len(without.Acked) != 2 {
		t.Fatalf("without the check: %+v", *without)
	}
	with, _ := Scenario(exampleSeed, Config{Guard: true})
	if with.Final != 19 || with.Final != with.Expected() || with.Retries != 1 {
		t.Fatalf("with the check: %+v", *with)
	}
}
