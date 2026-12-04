package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type sent struct {
	from, to string
	msg      any
}

// fakeNet delivers synchronously and records every send; a copy of a change to a node in dropCopies is lost.
type fakeNet struct {
	names      []string
	handlers   []sim.Handler
	dropCopies []string
	sends      []sent
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, sent{from, to, msg})
	if _, ok := msg.(copyReq); ok && slices.Contains(n.dropCopies, to) {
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

func setup(cfg Config, dropCopies ...string) (*Outcome, *fakeNet, *fakeClock, *fakeMarker) {
	n, c, m := &fakeNet{dropCopies: dropCopies}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, cfg)
	c.runUntil(cfg.AtMs[refreshes-1])
	return out, n, c, m
}

var threeCopies = [refreshes]string{leader, follower2, follower3}

func cfgFor(keep bool, targets [refreshes]string) Config {
	return Config{Targets: targets, AtMs: [refreshes]int64{40, 80, 120}, Keep: keep}
}

func countReads(n *fakeNet) int {
	reads := 0
	for _, s := range n.sends {
		if _, ok := s.msg.(readReq); ok {
			reads++
		}
	}
	return reads
}

func TestWithoutMemoryAnOlderAnswerAfterANewerOneIsShown(t *testing.T) {
	out, _, _, _ := setup(cfgFor(false, [refreshes]string{leader, follower2, follower3}), follower2)
	if out.Readings[0].Version != 2 || out.Readings[1].Version != 1 || out.Readings[2].Version != 2 {
		t.Fatalf("got %+v, want 2 then 1 then 2", out.Readings)
	}
	if Correct(*out) {
		t.Fatal("Correct accepted a version that went down")
	}
}

func TestMemorySkipsALowerAnswerAndAsksTheNextUntriedCopy(t *testing.T) {
	out, n, _, m := setup(cfgFor(true, [refreshes]string{leader, follower2, follower3}), follower2)
	second := out.Readings[1]
	if !second.Done || second.Version != 2 || second.From != leader || !slices.Equal(second.Skipped, []string{follower2}) {
		t.Fatalf("second refresh: %+v", second)
	}
	if !Correct(*out) || countReads(n) != 4 || !slices.Contains(m.tags, "skier:read_skipped") {
		t.Fatalf("reads %d, tags %v, readings %+v", countReads(n), m.tags, out.Readings)
	}
}

func TestMemoryKeepsAnAnswerEqualToTheHighestShown(t *testing.T) {
	out, n, _, _ := setup(cfgFor(true, [refreshes]string{leader, leader, follower3}))
	if countReads(n) != 3 || len(out.Readings[1].Skipped) != 0 || out.Readings[1].Version != 2 {
		t.Fatalf("an equal version was skipped: %+v", out.Readings)
	}
}

func TestMemoryTriesEveryCopyOnceThenLeavesTheRefreshUnanswered(t *testing.T) {
	n, m := &fakeNet{}, &fakeMarker{}
	out := &Outcome{}
	for _, name := range copies {
		n.AddNode(name, &replica{name: name, net: n, value: oldTotal, version: startVer})
	}
	r := &reader{net: n, mark: m, cfg: cfgFor(true, threeCopies), out: out, seen: 5}
	n.AddNode(readerNode, r)
	r.begin(0)()
	if out.Readings[0].Done || countReads(n) != 3 || len(out.Readings[0].Skipped) != 3 {
		t.Fatalf("reads %d, reading %+v", countReads(n), out.Readings[0])
	}
}

func TestAHigherAnswerRaisesTheBarForTheNextRefresh(t *testing.T) {
	n, m := &fakeNet{}, &fakeMarker{}
	n.AddNode(leader, &replica{name: leader, net: n, value: newTotal, version: 4})
	n.AddNode(follower2, &replica{name: follower2, net: n, value: oldTotal, version: 3})
	out := &Outcome{}
	r := &reader{net: n, mark: m, cfg: cfgFor(true, [refreshes]string{leader, follower2, follower3}), out: out}
	n.AddNode(readerNode, r)
	r.begin(0)()
	r.begin(1)()
	if r.seen != 4 || out.Readings[1].From != leader || !slices.Equal(out.Readings[1].Skipped, []string{follower2}) {
		t.Fatalf("seen %d, readings %+v", r.seen, out.Readings)
	}
}

func TestAnAnswerThatArrivesWhenNothingIsAwaitedIsIgnored(t *testing.T) {
	out := &Outcome{}
	r := &reader{net: &fakeNet{}, mark: &fakeMarker{}, cfg: cfgFor(true, threeCopies), out: out}
	r.Receive(leader, readResp{Value: newTotal, Version: 2})
	if out.Readings[0].Done {
		t.Fatal("an unrequested answer was shown")
	}
}

func TestAFollowerIgnoresACopyOlderThanItsOwn(t *testing.T) {
	r := &replica{name: follower2, net: &fakeNet{}, value: "40 cm", version: 5}
	r.Receive(leader, copyReq{Value: newTotal, Version: 2})
	if r.version != 5 || r.value != "40 cm" {
		t.Fatalf("an older copy replaced a newer one: %+v", *r)
	}
}

func TestSimulatedWorldGoesBackwardsWithoutMemoryNotWith(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleFaults(), exampleEndMs)
	if Correct(*without) || without.Readings[1].Version != 1 || without.Readings[1].From != follower2 {
		t.Fatalf("without memory: %+v", without.Readings)
	}
	with, w := Scenario(exampleSeed, exampleConfig(true), exampleFaults(), exampleEndMs)
	if !Correct(*with) || with.Readings[1].Version != 2 || !slices.Equal(with.Readings[1].Skipped, []string{follower2}) {
		t.Fatalf("with memory: %+v", with.Readings)
	}
	if w.Metrics.Get("messages") != 11 {
		t.Fatalf("messages %d, want 11", w.Metrics.Get("messages"))
	}
}

type sink struct{}

func (sink) Receive(string, any) {}

func TestALateAnswerIsNeverCreditedToTheNextRefresh(t *testing.T) {
	n := &fakeNet{}
	for _, name := range copies {
		n.AddNode(name, sink{}) // nobody answers by itself: the test delivers answers by hand
	}
	out := &Outcome{}
	r := &reader{net: n, mark: &fakeMarker{}, cfg: cfgFor(true, threeCopies), out: out}
	r.begin(0)()
	r.begin(1)() // refresh 1 starts before refresh 0 was answered
	r.Receive(leader, readResp{Refresh: 0, Value: newTotal, Version: 2})
	if out.Readings[1].Done || out.Readings[0].Done {
		t.Fatalf("a late answer to refresh 0 was credited: %+v", out.Readings)
	}
	r.Receive(follower2, readResp{Refresh: 1, Value: newTotal, Version: 2})
	if !out.Readings[1].Done || out.Readings[1].From != follower2 {
		t.Fatalf("the answer to refresh 1 was not shown: %+v", out.Readings)
	}
}
