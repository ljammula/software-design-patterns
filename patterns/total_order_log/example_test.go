package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type sent struct {
	from, to string
	msg      any
}

// fakeNet queues every send and delivers first in, first out when told to.
type fakeNet struct {
	handlers map[string]sim.Handler
	queue    []sent
	log      []sent
}

func newNet() *fakeNet { return &fakeNet{handlers: map[string]sim.Handler{}} }

func (n *fakeNet) AddNode(name string, h sim.Handler) { n.handlers[name] = h }

func (n *fakeNet) Send(from, to string, msg any) {
	n.queue = append(n.queue, sent{from, to, msg})
	n.log = append(n.log, sent{from, to, msg})
}

func (n *fakeNet) flush() {
	for len(n.queue) > 0 {
		s := n.queue[0]
		n.queue = n.queue[1:]
		n.handlers[s.to].Receive(s.from, s.msg)
	}
}

type timer struct {
	at int64
	fn func()
}

type fakeClock struct {
	now    int64
	timers []timer
	net    *fakeNet
}

func (c *fakeClock) Now() int64 { return c.now }

func (c *fakeClock) After(_ string, ms int64, fn func()) {
	c.timers = append(c.timers, timer{c.now + ms, fn})
}

// runUntil fires every timer due at or before t, earliest first, delivering queued messages after each.
func (c *fakeClock) runUntil(t int64) {
	for {
		slices.SortStableFunc(c.timers, func(a, b timer) int { return int(a.at - b.at) })
		if len(c.timers) == 0 || c.timers[0].at > t {
			c.now = max(c.now, t)
			return
		}
		next := c.timers[0]
		c.timers = c.timers[1:]
		c.now = next.at
		next.fn()
		c.net.flush()
	}
}

type fakeMarks struct{ tags []string }

func (m *fakeMarks) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func setup(cfg Config) (*Outcome, *fakeNet, *fakeClock, *fakeMarks) {
	n, m := newNet(), &fakeMarks{}
	c := &fakeClock{net: n}
	return Run(n, c, m, cfg), n, c, m
}

func twoUpdates(sequenced bool) Config {
	return Config{Sequenced: sequenced, Updates: []Update{
		{"manager-a", 0, KindAdd, 3}, {"manager-b", 10, KindDouble, 0},
	}}
}

func TestApplyAddsAndDoubles(t *testing.T) {
	if apply(10, KindAdd, 3) != 13 || apply(10, KindDouble, 0) != 20 || apply(apply(10, KindAdd, 3), KindDouble, 0) != 26 ||
		apply(apply(10, KindDouble, 0), KindAdd, 3) != 23 {
		t.Fatal("apply is wrong")
	}
}

func TestWithoutASequencerEachManagerSendsToEveryWindow(t *testing.T) {
	_, n, c, _ := setup(twoUpdates(false))
	c.runUntil(50)
	toWindows, toSequencer := 0, 0
	for _, s := range n.log {
		if s.to == sequencerName {
			toSequencer++
		} else {
			toWindows++
		}
	}
	if toWindows != 6 || toSequencer != 0 {
		t.Fatalf("%d sends to windows, %d to the sequencer", toWindows, toSequencer)
	}
}

func TestAWindowAppliesPlainUpdatesInArrivalOrder(t *testing.T) {
	out, n, _, _ := setup(twoUpdates(false))
	w := n.handlers["window-1"]
	w.Receive("manager-b", update{ID: 2, Kind: KindDouble})
	w.Receive("manager-a", update{ID: 1, Kind: KindAdd, Arg: 3})
	st := out.Windows[0]
	if !slices.Equal(st.Applied, []int{2, 1}) || st.Price != 23 {
		t.Fatalf("applied %v, price %d", st.Applied, st.Price)
	}
}

func TestSequencerNumbersUpdatesAndSendsEachToEveryWindow(t *testing.T) {
	_, n, c, m := setup(twoUpdates(true))
	c.runUntil(50)
	var seqs []int
	for _, s := range n.log {
		if sq, ok := s.msg.(sequenced); ok && s.to == "window-2" {
			seqs = append(seqs, sq.Seq)
		}
	}
	if !slices.Equal(seqs, []int{1, 2}) {
		t.Fatalf("window-2 was sent numbers %v", seqs)
	}
	count := 0
	for _, tag := range m.tags {
		if tag == "sequencer:ordered" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("ordered marked %d times, marks %v", count, m.tags)
	}
}

func TestANumberedWindowHoldsBackUntilTheGapIsFilled(t *testing.T) {
	out, n, _, m := setup(twoUpdates(true))
	w := n.handlers["window-1"]
	w.Receive(sequencerName, sequenced{Seq: 2, U: update{ID: 2, Kind: KindDouble}})
	if len(out.Windows[0].Applied) != 0 {
		t.Fatalf("applied %v with number 1 missing", out.Windows[0].Applied)
	}
	w.Receive(sequencerName, sequenced{Seq: 1, U: update{ID: 1, Kind: KindAdd, Arg: 3}})
	st := out.Windows[0]
	if !slices.Equal(st.Applied, []int{1, 2}) || st.Price != 26 {
		t.Fatalf("applied %v, price %d", st.Applied, st.Price)
	}
	if !slices.Contains(m.tags, "window-1:out_of_order") {
		t.Fatalf("no out_of_order mark: %v", m.tags)
	}
}

func TestOutOfOrderIsMarkedOnceWhateverTheNumberOfInversions(t *testing.T) {
	_, n, _, m := setup(twoUpdates(false))
	w2, w3 := n.handlers["window-2"], n.handlers["window-3"]
	w2.Receive("manager-b", update{ID: 3})
	w2.Receive("manager-a", update{ID: 2})
	w2.Receive("manager-a", update{ID: 1})
	w3.Receive("manager-b", update{ID: 3})
	w3.Receive("manager-a", update{ID: 1})
	early := 0
	for _, tag := range m.tags {
		if tag == "window-2:out_of_order" || tag == "window-3:out_of_order" {
			early++
		}
	}
	if early != 1 || !slices.Contains(m.tags, "window-2:out_of_order") {
		t.Fatalf("marks %v", m.tags)
	}
}

func TestAllAppliedIsMarkedOnceWhenTheLastWindowFinishes(t *testing.T) {
	out, _, c, m := setup(twoUpdates(true))
	c.runUntil(100)
	count := 0
	for _, tag := range m.tags {
		if strings.HasSuffix(tag, ":all_applied") {
			count++
		}
	}
	if count != 1 || out.done != windows {
		t.Fatalf("all_applied marked %d times, %d windows done, marks %v", count, out.done, m.tags)
	}
}

func TestSimulatedWorldWithoutASequencerDivergesAndWithOneAgrees(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleFaults())
	with, _ := Scenario(exampleSeed, exampleConfig(true), exampleFaults())
	prices := func(o *Outcome) [3]int { return [3]int{o.Windows[0].Price, o.Windows[1].Price, o.Windows[2].Price} }
	if prices(without) != [3]int{114, 86, 114} || Correct(*without) {
		t.Fatalf("without: %v", prices(without))
	}
	if prices(with) != [3]int{114, 114, 114} || !Correct(*with) {
		t.Fatalf("with: %v", prices(with))
	}
	if !slices.Equal(without.Windows[1].Applied, []int{2, 4, 6, 1, 3, 5}) {
		t.Fatalf("window-2 applied %v", without.Windows[1].Applied)
	}
}
