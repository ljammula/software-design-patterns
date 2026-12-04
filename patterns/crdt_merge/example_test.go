package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type sent struct{ from, to string }

// fakeNet delivers synchronously and records each gossip send; a send from or to a node in cut is lost.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	cut      []string
	sends    []sent
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, sent{from, to})
	if slices.Contains(n.cut, from) || slices.Contains(n.cut, to) {
		return
	}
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

// run wires a config on fakes with the nodes in cut unreachable until healAt (0 means never), and runs to the report.
func run(cfg Config, cut []string, healAt int64) (*Outcome, *fakeNet, *fakeMarker) {
	n, c, m := &fakeNet{cut: cut}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, cfg)
	if healAt > 0 {
		c.After("test", healAt, func() { n.cut = nil })
	}
	c.runUntil(cfg.ReportAtMs)
	return out, n, m
}

func TestOneNumberKeepsTheLargerAndLosesTheOtherSidesTins(t *testing.T) {
	a, b := &oneNumber{}, &oneNumber{}
	a.add(4)
	b.add(3)
	if a.merge(b.state()) {
		t.Fatal("a smaller number changed the larger one")
	}
	if !b.merge(a.state()) || b.total() != 4 || a.total() != 4 {
		t.Fatalf("a %d, b %d, want both 4 although 7 tins were handed in", a.total(), b.total())
	}
}

func TestPerPointAddChangesOnlyTheOwnEntry(t *testing.T) {
	c := &perPoint{self: 1}
	c.add(3)
	c.add(2)
	if c.counts != (Counts{0, 5, 0}) || c.total() != 5 {
		t.Fatalf("counts %v", c.counts)
	}
}

func TestPerPointMergeIsCommutativeAssociativeAndIdempotent(t *testing.T) {
	states := []Counts{{4, 0, 0}, {0, 5, 2}, {1, 3, 7}}
	merged := func(order []int) Counts {
		c := &perPoint{self: 0}
		for _, i := range order {
			c.merge(states[i])
		}
		return c.counts
	}
	want := Counts{4, 5, 7}
	for _, order := range [][]int{{0, 1, 2}, {2, 1, 0}, {1, 2, 0}, {0, 0, 1, 2, 2, 1}} {
		if got := merged(order); got != want {
			t.Errorf("order %v: %v, want %v", order, got, want)
		}
	}
}

func TestPerPointMergeReportsWhetherItChangedAnything(t *testing.T) {
	c := &perPoint{self: 0, counts: Counts{4, 1, 0}}
	if c.merge(Counts{3, 1, 0}) {
		t.Fatal("older news reported a change")
	}
	if !c.merge(Counts{3, 2, 0}) || c.counts != (Counts{4, 2, 0}) {
		t.Fatalf("counts %v", c.counts)
	}
}

func TestPerPointNeverCountsATinTwiceWhenStateArrivesAgain(t *testing.T) {
	a, b := &perPoint{self: 0}, &perPoint{self: 1}
	a.add(4)
	for range 3 {
		b.merge(a.state())
		a.merge(b.state())
	}
	if a.total() != 4 || b.total() != 4 {
		t.Fatalf("a %d, b %d, want 4", a.total(), b.total())
	}
}

func spacedBatches() []Inc {
	return []Inc{{At: 100, Point: 0, Tins: 4}, {At: 300, Point: 1, Tins: 3}, {At: 500, Point: 2, Tins: 5}}
}

func baseConfig(perPoint bool) Config {
	return Config{Incs: spacedBatches(), GossipEveryMs: 50, GossipUntilMs: 900, ReportAtMs: 1000, PerPoint: perPoint}
}

func TestBothCountersAgreeWhenBatchesAreSpacedAndNothingFails(t *testing.T) {
	for _, perPoint := range []bool{false, true} {
		out, _, _ := run(baseConfig(perPoint), nil, 0)
		if !Correct(*out) || out.HandedIn != 12 {
			t.Errorf("perPoint=%v: %+v", perPoint, *out)
		}
	}
}

func TestACutPointLosesTinsWithOneNumberButNotWithCountsPerPoint(t *testing.T) {
	cfg := func(perPoint bool) Config {
		c := baseConfig(perPoint)
		c.Incs = []Inc{{At: 100, Point: 0, Tins: 4}, {At: 120, Point: 1, Tins: 3}, {At: 140, Point: 2, Tins: 5}}
		return c
	}
	without, _, _ := run(cfg(false), []string{"r2"}, 400)
	if Correct(*without) || without.Reports != [3]int64{5, 5, 5} {
		t.Fatalf("one number: %+v", *without)
	}
	with, _, _ := run(cfg(true), []string{"r2"}, 400)
	if !Correct(*with) || with.Reports != [3]int64{12, 12, 12} {
		t.Fatalf("per point: %+v", *with)
	}
}

func TestEachPointSendsOnlyToTheNextPointInTheRing(t *testing.T) {
	_, n, _ := run(baseConfig(true), nil, 0)
	for _, s := range n.sends {
		want := map[string]string{"r1": "r2", "r2": "r3", "r3": "r1"}[s.from]
		if s.to != want {
			t.Fatalf("%s sent to %s, want %s", s.from, s.to, want)
		}
	}
	if len(n.sends) == 0 {
		t.Fatal("no gossip was sent")
	}
}

func TestReportsAreMarkedAndAnUnsettledRunIsNotCorrect(t *testing.T) {
	out, _, m := run(baseConfig(true), nil, 0)
	if !out.Settled || !slices.Contains(m.tags, "r1:settled") || !slices.Contains(m.tags, "r2:add") || !slices.Contains(m.tags, "r3:merge") {
		t.Fatalf("tags %v", m.tags)
	}
	if Correct(Outcome{HandedIn: 0, Reports: [3]int64{}}) {
		t.Fatal("a run that never reported was accepted")
	}
}

func TestSimulatedWorldLosesTinsWithOneNumberNotWithCountsPerPoint(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleFaults(), exampleEndMs)
	if Correct(*without) || without.Reports != [3]int64{5, 5, 5} || without.HandedIn != 14 {
		t.Fatalf("one number: %+v", *without)
	}
	with, _ := Scenario(exampleSeed, exampleConfig(true), exampleFaults(), exampleEndMs)
	if !Correct(*with) || with.Reports != [3]int64{14, 14, 14} {
		t.Fatalf("per point: %+v", *with)
	}
}

func TestAppliedCountsTheBatchesTheRunReallyAccepted(t *testing.T) {
	cfg := baseConfig(true)
	cfg.ReportAtMs = 400 // the batch at 500 comes after the report time and the run stops there
	out, _, _ := run(cfg, nil, 0)
	if out.Applied != 2 {
		t.Fatalf("applied %d of 3 batches, want the 2 that came before the end", out.Applied)
	}
}
