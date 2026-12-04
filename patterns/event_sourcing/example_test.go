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
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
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
		next.fn()
	}
}

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func runFake(cfg Config) (*Outcome, *fakeMarker) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, cfg)
	c.runUntil(readAtMs)
	return out, m
}

func TestApplyKeepsTheTankInsideItsLimits(t *testing.T) {
	if got := apply(BugNone, 900, 300); got != capacity {
		t.Errorf("refill past the cap gave %d", got)
	}
	if got := apply(BugNone, 100, -300); got != 0 {
		t.Errorf("draw below empty gave %d", got)
	}
	if got := apply(BugNone, 500, -150); got != 350 {
		t.Errorf("plain draw gave %d", got)
	}
}

func TestBugsChangeOnlyBigMoves(t *testing.T) {
	if apply(BugSkipsDraw, 500, -150) != 500 || apply(BugSkipsDraw, 500, -50) != 450 || apply(BugSkipsDraw, 500, 150) != 650 {
		t.Error("the skip bug touched the wrong moves")
	}
	if apply(BugHalfRefill, 500, 150) != 575 || apply(BugHalfRefill, 500, 50) != 550 || apply(BugHalfRefill, 500, -150) != 350 {
		t.Error("the half-refill bug touched the wrong moves")
	}
}

func TestFoldStartsFromTheStartingLevel(t *testing.T) {
	if Fold(BugNone, nil) != startLevel || Fold(BugNone, []int64{100, -50}) != 550 {
		t.Fatal("fold is wrong")
	}
}

func TestLogAndFixRebuildTheTrueLevel(t *testing.T) {
	cfg := Config{Keep: true, Bug: BugSkipsDraw, Moves: []int64{-150, 120, -180, 90}, DeployAt: 70}
	out, m := runFake(cfg)
	if !out.ReadDone || out.Level != Fold(BugNone, cfg.Moves) {
		t.Fatalf("got %+v", *out)
	}
	if out.Records != 4 || !slices.Equal(out.Delivered, cfg.Moves) {
		t.Fatalf("records %d, delivered %v", out.Records, out.Delivered)
	}
	if !slices.Contains(m.tags, "store:fix_deployed") || !slices.Contains(m.tags, "reader:level_read") {
		t.Fatalf("marks %v", m.tags)
	}
}

func TestInPlaceStateKeepsTheCorruptionAfterTheFix(t *testing.T) {
	cfg := Config{Keep: false, Bug: BugSkipsDraw, Moves: []int64{-150, 120, -180, 90}, DeployAt: 70}
	out, _ := runFake(cfg)
	if out.Level == Fold(BugNone, cfg.Moves) || out.Records != 1 {
		t.Fatalf("got %+v", *out)
	}
}

func TestFixedReleaseFromTheStartNeedsNoRepair(t *testing.T) {
	for _, keep := range []bool{false, true} {
		cfg := Config{Keep: keep, Bug: BugNone, Moves: []int64{-150, 120, 400, -180}, DeployAt: 50}
		out, _ := runFake(cfg)
		if out.Level != Fold(BugNone, cfg.Moves) {
			t.Errorf("keep=%v: %+v", keep, *out)
		}
	}
}

func TestMovesAfterTheFixUseTheFixedRules(t *testing.T) {
	cfg := Config{Keep: false, Bug: BugHalfRefill, Moves: []int64{200, 200}, DeployAt: 30}
	out, _ := runFake(cfg)
	// the first refill is halved by the buggy release, the second is counted in full by the fixed one
	if out.Level != 500+100+200 {
		t.Fatalf("level %d", out.Level)
	}
}

func TestSimulatedWorldInPlaceWrongLogRight(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false))
	with, _ := Scenario(exampleSeed, exampleConfig(true))
	truth := Fold(BugNone, exampleMoves)
	if !without.ReadDone || without.Level == truth {
		t.Fatalf("in place: %+v, true %d", *without, truth)
	}
	if !with.ReadDone || with.Level != truth || with.Records != int64(len(exampleMoves)) {
		t.Fatalf("log: %+v, true %d", *with, truth)
	}
}
