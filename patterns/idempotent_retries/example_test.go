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

// fakeNet delivers synchronously and records every send; sends to a silent node are lost, and so are
// answers from a node in lostAnswers.
type fakeNet struct {
	names       []string
	handlers    []sim.Handler
	silent      []string
	lostAnswers []string
	sends       []sent
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, sent{from, to, msg})
	if slices.Contains(n.silent, to) {
		return
	}
	if _, ok := msg.(reply); ok && slices.Contains(n.lostAnswers, from) {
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

func setup(cfg Config, n *fakeNet) (*Outcome, *fakeClock, *fakeMarker) {
	c, m := &fakeClock{}, &fakeMarker{}
	return Run(n, c, m, cfg), c, m
}

func TestAnAddRequestMadeTwiceAddsTwice(t *testing.T) {
	n := &fakeNet{lostAnswers: []string{"zone-2"}}
	out, c, _ := setup(Config{}, n)
	c.runUntil(retryMs) // the first send and one resend: the answers from zone-2 were lost
	z := out.Zones[1]
	if z.Applied != 2 || z.Value != z.Before+2*stepMin {
		t.Fatalf("zone-2 after one resend: %+v", z)
	}
}

func TestASetRequestMadeTwiceLeavesTheSameValue(t *testing.T) {
	n := &fakeNet{lostAnswers: []string{"zone-2"}}
	out, c, _ := setup(Config{Absolute: true}, n)
	c.runUntil(3 * retryMs)
	z := out.Zones[1]
	if z.Applied != maxTries || z.Value != z.Target {
		t.Fatalf("zone-2 after every resend: %+v", z)
	}
}

func TestAnAnswerStopsTheResends(t *testing.T) {
	n := &fakeNet{}
	out, c, m := setup(Config{}, n)
	c.runUntil(10 * retryMs)
	for _, z := range out.Zones {
		if z.Applied != 1 || !z.Acked || z.GaveUp {
			t.Fatalf("%+v", z)
		}
	}
	if slices.Contains(m.tags, "phone:retry") {
		t.Fatal("the phone resent a request that was answered")
	}
}

func TestPhoneSendsMaxTriesTimesThenGivesUp(t *testing.T) {
	n := &fakeNet{silent: []string{"zone-1"}}
	out, c, _ := setup(Config{}, n)
	c.runUntil(10 * retryMs)
	toZone1, ids := 0, []int64{}
	for _, s := range n.sends {
		if r, ok := s.msg.(addReq); ok && s.to == "zone-1" {
			toZone1++
			ids = append(ids, r.ID)
		}
	}
	if toZone1 != maxTries || !out.Zones[0].GaveUp || out.Zones[0].Acked {
		t.Fatalf("sends %d, zone %+v", toZone1, out.Zones[0])
	}
	if !slices.Equal(ids, []int64{1, 1, 1, 1}) {
		t.Fatalf("a resend changed the request id: %v", ids)
	}
	if out.DoneAt != maxTries*retryMs {
		t.Fatalf("done at %d, want %d", out.DoneAt, maxTries*retryMs)
	}
}

func TestAnAnswerFromAnotherRequestDoesNotCountAsAnAnswer(t *testing.T) {
	n := &fakeNet{silent: []string{"zone-1"}}
	out, _, _ := setup(Config{}, n)
	n.handlers[slices.Index(n.names, phone)].Receive("zone-1", reply{ID: 99})
	if out.Zones[0].Acked {
		t.Fatal("a stray answer was accepted")
	}
}

func TestSimulatedWorldAddDoublesWhereAnswersWereLostSetDoesNot(t *testing.T) {
	without, _ := Simulate(exampleSeed, Config{}, exampleFaults(), exampleEnd, 0)
	with, _ := Simulate(exampleSeed, Config{Absolute: true}, exampleFaults(), exampleEnd, 0)
	if got := rightZones(without); got != 1 {
		t.Fatalf("add request: %d zones right, want only the zone whose answer was not lost", got)
	}
	if got := rightZones(with); got != 3 {
		t.Fatalf("set request: %d zones right, want all", got)
	}
	for i, applied := range []int{1, 3, 2} {
		if with.Zones[i].Applied != applied || without.Zones[i].Applied != applied {
			t.Errorf("zone %d applied %d and %d times, want %d both", i+1, without.Zones[i].Applied, with.Zones[i].Applied, applied)
		}
	}
}

func TestEveryAnswerLostStillEndsRightWithSetAndWrongWithAdd(t *testing.T) {
	faults := []sim.Fault{sim.Drop("*", phone, 0, exampleEnd, 1000)}
	without, _ := Simulate(exampleSeed, Config{}, faults, exampleEnd, 0)
	with, _ := Simulate(exampleSeed, Config{Absolute: true}, faults, exampleEnd, 0)
	if Correct(*without) || !Correct(*with) {
		t.Fatalf("without %+v, with %+v", *without, *with)
	}
	if without.Zones[0].Value != 20+maxTries*stepMin {
		t.Fatalf("zone-1 ended at %d", without.Zones[0].Value)
	}
}
