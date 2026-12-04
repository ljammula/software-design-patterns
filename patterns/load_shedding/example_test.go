package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously and records every message it carries.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	sent     []any
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sent = append(n.sent, msg)
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

type timer struct {
	at int64
	fn func()
}

// fakeClock runs timers in time order when told to, moving its own time to each timer's due time.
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

func setup(cfg Config) (*Outcome, *fakeClock, *fakeMarker) {
	c, m := &fakeClock{}, &fakeMarker{}
	return Run(&fakeNet{}, c, m, cfg), c, m
}

// gaps is n requests, each sent gap ms after the one before.
func gaps(n int, gap int64) []int64 {
	g := make([]int64, n)
	for i := range g {
		g[i] = gap
	}
	return g
}

func TestServerWithoutABoundQueuesEveryRequest(t *testing.T) {
	out, c, _ := setup(Config{ServiceMs: 10, DeadlineMs: 1000, Gaps: gaps(5, 1)})
	c.runUntil(1000)
	if out.Rejected != 0 || out.InTime != 5 || out.Latencies[4] != 5*10-4 {
		t.Fatalf("%+v", *out)
	}
}

func TestServerTurnsAwayTheRequestPastTheBound(t *testing.T) {
	// Three requests land while the first is in service: the bound of 2 admits two and refuses the third.
	out, c, m := setup(Config{Shed: true, Bound: 2, ServiceMs: 10, DeadlineMs: 1000, Gaps: gaps(3, 1)})
	c.runUntil(1000)
	if out.Rejected != 1 || out.InTime != 2 || !slices.Contains(m.tags, "server:shed") {
		t.Fatalf("%+v marks %v", *out, m.tags)
	}
}

func TestBoundCountsTheRequestInService(t *testing.T) {
	// A request arrives after the first finished: the queue is empty again, so nothing is refused.
	out, c, _ := setup(Config{Shed: true, Bound: 1, ServiceMs: 10, DeadlineMs: 1000, Gaps: []int64{1, 20}})
	c.runUntil(1000)
	if out.Rejected != 0 || out.InTime != 2 {
		t.Fatalf("%+v", *out)
	}
}

func TestAnswerAfterTheDeadlineIsLateNotInTime(t *testing.T) {
	// The second request waits for the first: answered at 20 ms - 1 ms = 19 ms after asking, past a 15 ms deadline.
	out, c, m := setup(Config{ServiceMs: 10, DeadlineMs: 15, Gaps: gaps(2, 1)})
	c.runUntil(1000)
	if out.InTime != 1 || out.Late != 1 || !slices.Contains(m.tags, "clients:late_reply") {
		t.Fatalf("%+v marks %v", *out, m.tags)
	}
}

func TestEveryOutcomeIsCountedOnceAndDrainedMarkedAtTheEnd(t *testing.T) {
	out, c, m := setup(Config{Shed: true, Bound: 2, ServiceMs: 10, DeadlineMs: 15, Gaps: gaps(6, 1)})
	c.runUntil(1000)
	if out.InTime+out.Late+out.Rejected != out.Sent || out.Sent != 6 {
		t.Fatalf("%+v", *out)
	}
	if m.tags[len(m.tags)-1] != "clients:drained" {
		t.Fatalf("marks %v", m.tags)
	}
}

func TestSimulatedWindowLateWithoutABoundOnTimeWithOne(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleRunMs, 0)
	if without.Late == 0 || without.Rejected != 0 || without.InTime+without.Late != exampleRequests {
		t.Fatalf("without: %+v", *without)
	}
	with, _ := Scenario(exampleSeed, exampleConfig(true), exampleRunMs, 0)
	if with.Late != 0 || with.Rejected == 0 || with.InTime+with.Rejected != exampleRequests {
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
