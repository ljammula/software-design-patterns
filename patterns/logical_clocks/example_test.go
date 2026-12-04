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

// fakeNet delivers synchronously and records every send.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	sends    []sent
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, sent{from, to, msg})
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

type timer struct {
	at int64
	fn func()
}

// fakeClock gives each node its own reading: true time plus the node's offset.
type fakeClock struct {
	now    int64
	offset map[string]int64
	timers []timer
}

func (c *fakeClock) NodeNow(node string) int64 { return c.now + c.offset[node] }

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

func setup(cfg Config, offset map[string]int64) (*Outcome, *fakeNet, *fakeClock, *fakeMarker) {
	n, c, m := &fakeNet{}, &fakeClock{offset: offset}, &fakeMarker{}
	return Run(n, c, m, cfg), n, c, m
}

func stamps(o *Outcome) []int64 {
	var s []int64
	for _, e := range o.Events {
		s = append(s, e.Stamp)
	}
	return s
}

func TestRescueRunsThroughTheTowersInOrder(t *testing.T) {
	out, _, c, m := setup(Config{Lamport: true}, nil)
	c.runUntil(10000)
	var towers []string
	for _, e := range out.Events {
		towers = append(towers, e.Tower)
	}
	if !slices.Equal(towers, []string{"tower-1", "tower-2", "tower-3", "tower-1"}) {
		t.Fatalf("towers %v", towers)
	}
	if !slices.Equal(m.tags, []string{"tower-1:raised", "tower-2:sent", "tower-3:reached", "tower-1:closed"}) {
		t.Fatalf("marks %v", m.tags)
	}
}

func TestPhysicalStampIsTheTowersOwnClockReading(t *testing.T) {
	out, _, c, _ := setup(Config{}, map[string]int64{"tower-2": -120})
	c.runUntil(10000)
	want := []int64{200, 230 - 120, 260, 290}
	if !slices.Equal(stamps(out), want) {
		t.Fatalf("stamps %v, want %v", stamps(out), want)
	}
}

func TestLamportReceiveJumpsPastTheMessageCounter(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := &Outcome{}
	tw := &tower{name: "tower-2", net: n, clock: c, mark: m, cfg: Config{Lamport: true}, out: out, counter: 3}
	n.AddNode("tower-3", &tower{name: "tower-3", net: n, clock: c, mark: m, cfg: Config{Lamport: true}, out: out})
	tw.Receive("tower-1", stampedRelay{Step: 1, Counter: 10})
	c.runUntil(reactMs)
	if tw.counter != 11 || out.Events[0].Stamp != 11 {
		t.Fatalf("counter %d, stamp %d, want 11", tw.counter, out.Events[0].Stamp)
	}
}

func TestLamportReceiveKeepsItsOwnCounterWhenAhead(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := &Outcome{}
	tw := &tower{name: "tower-2", net: n, clock: c, mark: m, cfg: Config{Lamport: true}, out: out, counter: 20}
	n.AddNode("tower-3", &tower{name: "tower-3", net: n, clock: c, mark: m, cfg: Config{Lamport: true}, out: out})
	tw.Receive("tower-1", stampedRelay{Step: 1, Counter: 10})
	c.runUntil(reactMs)
	if out.Events[0].Stamp != 21 {
		t.Fatalf("stamp %d, want 21", out.Events[0].Stamp)
	}
}

func TestOnlyTheLamportArmSendsACounter(t *testing.T) {
	_, plain, cp, _ := setup(Config{}, nil)
	cp.runUntil(10000)
	_, lamport, cl, _ := setup(Config{Lamport: true}, nil)
	cl.runUntil(10000)
	for _, s := range plain.sends {
		if _, ok := s.msg.(relay); !ok {
			t.Fatalf("plain arm sent %T", s.msg)
		}
	}
	for _, s := range lamport.sends {
		if _, ok := s.msg.(stampedRelay); !ok {
			t.Fatalf("lamport arm sent %T", s.msg)
		}
	}
	if len(plain.sends) != 3 || len(lamport.sends) != 3 {
		t.Fatalf("sends %d and %d, want 3 each", len(plain.sends), len(lamport.sends))
	}
}

func TestBoardSortsByStampThenTower(t *testing.T) {
	o := Outcome{Events: []Event{
		{Step: 0, Tower: "tower-1", Stamp: 5}, {Step: 1, Tower: "tower-3", Stamp: 5}, {Step: 2, Tower: "tower-2", Stamp: 5}, {Step: 3, Tower: "tower-1", Stamp: 1},
	}}
	var order []int
	for _, e := range Board(o) {
		order = append(order, e.Step)
	}
	if !slices.Equal(order, []int{3, 0, 2, 1}) {
		t.Fatalf("order %v", order)
	}
	if o.Events[0].Stamp != 5 || o.Events[3].Step != 3 {
		t.Fatal("Board changed the outcome")
	}
}

func TestSimulatedWorldBehindClockSortsEffectBeforeCause(t *testing.T) {
	without, _ := Simulate(exampleSeed, Config{}, exampleFaults(), exampleEnd, 0)
	with, _ := Simulate(exampleSeed, Config{Lamport: true}, exampleFaults(), exampleEnd, 0)
	if Correct(*without) {
		t.Fatalf("own clocks kept causes first: %+v", without.Events)
	}
	if board := Board(*without); board[0].Step != 1 {
		t.Fatalf("the boat sent should sort first on tower-2's slow clock, got %+v", board)
	}
	if !Correct(*with) || !slices.Equal(stamps(with), []int64{1, 2, 3, 4}) {
		t.Fatalf("lamport stamps %v", stamps(with))
	}
}
