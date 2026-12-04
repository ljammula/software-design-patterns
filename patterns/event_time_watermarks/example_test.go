package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type sent struct {
	to  string
	msg any
}

// fakeNet records every send without delivering it.
type fakeNet struct {
	sends []sent
}

func (n *fakeNet) AddNode(string, sim.Handler) {}

func (n *fakeNet) Send(_, to string, msg any) { n.sends = append(n.sends, sent{to, msg}) }

type timer struct {
	at int64
	fn func()
}

// fakeClock runs timers in time order when told to; tests also set now by hand.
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

type fakeMarker struct{ tags, results []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func (m *fakeMarker) Result(node, name, data string) {
	m.results = append(m.results, node+":"+name+":"+data)
}

type fixedCoin bool

func (c fixedCoin) PerThousand(int64) bool { return bool(c) }

func newDesk(cfg Config) (*desk, *fakeClock, *fakeMarker) {
	c, m := &fakeClock{}, &fakeMarker{}
	d := &desk{clock: c, mark: m, cfg: cfg, out: &Outcome{True: make([]int64, maxWindows)}}
	for i := range d.newest {
		d.newest[i] = -1
	}
	return d, c, m
}

// allHutsAt reports to the desk that every hut has sent up to time t, with no reading.
func allHutsAt(d *desk, t int64) {
	for i := 1; i <= huts; i++ {
		d.Receive(hutName(i), tickMsg{Src: i, T: t})
	}
}

func TestArrivalCountsAReadingInTheWindowItArrivesIn(t *testing.T) {
	d, c, m := newDesk(Config{Windows: 4})
	c.now = 105
	d.Receive("hut-1", tickMsg{Src: 1, T: 95, Reading: true}) // taken in window 0, arrives in window 1
	c.runUntil(200)
	if len(d.out.Emitted) != 1 || d.out.Emitted[0].Window != 1 || d.out.Emitted[0].Count != 1 || d.out.Emitted[0].AtMs != 200 {
		t.Fatalf("emitted %+v", d.out.Emitted)
	}
	if !slices.Contains(m.tags, "desk:lag") {
		t.Fatalf("no lag mark in %v", m.tags)
	}
}

func TestEventTimeCountsAReadingInTheWindowItWasTakenIn(t *testing.T) {
	d, c, _ := newDesk(Config{Windows: 4, EventTime: true, LatenessMs: 300})
	c.now = 105
	d.Receive("hut-1", tickMsg{Src: 1, T: 95, Reading: true})
	if d.counts[0] != 1 || d.counts[1] != 0 {
		t.Fatalf("counts %v", d.counts[:3])
	}
}

func TestWindowWaitsForTheSlowestHutAndTheAllowedLateness(t *testing.T) {
	d, c, _ := newDesk(Config{Windows: 4, EventTime: true, LatenessMs: 300})
	d.Receive("hut-1", tickMsg{Src: 1, T: 95, Reading: true})
	d.Receive("hut-1", tickMsg{Src: 1, T: 1000})
	d.Receive("hut-2", tickMsg{Src: 2, T: 1000})
	if len(d.out.Emitted) != 0 {
		t.Fatalf("emitted with hut-3 silent: %+v", d.out.Emitted)
	}
	d.Receive("hut-3", tickMsg{Src: 3, T: 399})
	if len(d.out.Emitted) != 0 {
		t.Fatalf("emitted before the watermark reached end plus lateness: %+v", d.out.Emitted)
	}
	c.now = 500
	d.Receive("hut-3", tickMsg{Src: 3, T: 400})
	if len(d.out.Emitted) != 1 || d.out.Emitted[0] != (Emission{Window: 0, Count: 1, AtMs: 500}) {
		t.Fatalf("emitted %+v", d.out.Emitted)
	}
}

func TestAReadingAfterItsWindowWasEmittedIsLateNotCounted(t *testing.T) {
	d, _, _ := newDesk(Config{Windows: 4, EventTime: true, LatenessMs: 0})
	d.Receive("hut-1", tickMsg{Src: 1, T: 50, Reading: true})
	allHutsAt(d, 100)
	d.Receive("hut-2", tickMsg{Src: 2, T: 60, Reading: true})
	if d.out.Late != 1 || len(d.out.Emitted) != 1 || d.out.Emitted[0].Count != 1 {
		t.Fatalf("late %d, emitted %+v", d.out.Late, d.out.Emitted)
	}
}

func TestHeldReadingsDropWhenTheirWindowIsEmitted(t *testing.T) {
	d, _, _ := newDesk(Config{Windows: 4, EventTime: true, LatenessMs: 0})
	for _, ts := range []int64{10, 20, 30} {
		d.Receive("hut-1", tickMsg{Src: 1, T: ts, Reading: true})
	}
	allHutsAt(d, 100)
	if d.out.PeakHeld != 3 || d.held != 0 {
		t.Fatalf("peak %d, held %d", d.out.PeakHeld, d.held)
	}
}

func TestHutReadsOnlyEarlyInTheWindowsAndKeepsTickingAfter(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, fixedCoin(true), Config{Windows: 2})
	c.runUntil(HorizonMs(Config{Windows: 2}))
	readings := 0
	for _, s := range n.sends {
		tick := s.msg.(tickMsg)
		if tick.Reading {
			readings++
			if tick.T%windowMs >= readUntilMs || tick.T >= 2*windowMs {
				t.Fatalf("reading at %d", tick.T)
			}
		}
	}
	if readings != huts*2*4 || out.True[0] != huts*4 || out.True[1] != huts*4 || out.True[2] != 0 {
		t.Fatalf("%d readings, truth %v", readings, out.True[:3])
	}
	last := n.sends[len(n.sends)-1].msg.(tickMsg)
	if last.T < 2*windowMs+tailMs-tickMs {
		t.Fatalf("ticks stopped at %d", last.T)
	}
}

func TestSimulatedWorldLaggingHutMiscountsByArrivalAndNotByEventTime(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		without, _ := Scenario(seed, exampleConfig(false), exampleFaults())
		with, _ := Scenario(seed, exampleConfig(true), exampleFaults())
		if Correct(*without) {
			t.Fatalf("seed %d: counting by arrival was right", seed)
		}
		if !Correct(*with) || with.Late != 0 {
			t.Fatalf("seed %d: event time wrong: emitted %+v, late %d", seed, with.Emitted, with.Late)
		}
	}
}

func TestLatenessShorterThanTheDelayDropsReadingsAndTheCountsAreWrong(t *testing.T) {
	for seed := uint64(1); seed <= 50; seed++ {
		cfg := Config{Windows: exampleWindows, EventTime: true, LatenessMs: 0}
		out, _ := Scenario(seed, cfg, exampleFaults())
		if out.Late == 0 || Correct(*out) {
			t.Fatalf("seed %d: late %d, correct %v with no allowed lateness", seed, out.Late, Correct(*out))
		}
		// Late readings are dropped, not corrected: no window is emitted twice.
		seen := map[int]bool{}
		for _, e := range out.Emitted {
			if seen[e.Window] {
				t.Fatalf("seed %d: window %d emitted twice", seed, e.Window)
			}
			seen[e.Window] = true
		}
	}
}
