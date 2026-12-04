package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously.
type fakeNet struct {
	handlers map[string]sim.Handler
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	if n.handlers == nil {
		n.handlers = map[string]sim.Handler{}
	}
	n.handlers[name] = h
}

func (n *fakeNet) Send(from, to string, msg any) { n.handlers[to].Receive(from, msg) }

type timer struct {
	at   int64
	node string
	fn   func()
}

// fakeClock runs timers in time order when told to. A test crashes a node by dropping its timers.
type fakeClock struct {
	now    int64
	timers []timer
}

func (c *fakeClock) Now() int64 { return c.now }

func (c *fakeClock) After(node string, ms int64, fn func()) {
	c.timers = append(c.timers, timer{c.now + ms, node, fn})
}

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
	}
}

func (c *fakeClock) crash(node string) {
	c.timers = slices.DeleteFunc(c.timers, func(t timer) bool { return t.node == node })
}

type fakeMarks struct {
	tags    []string
	results []string
}

func (m *fakeMarks) Mark(_, tag string)          { m.tags = append(m.tags, tag) }
func (m *fakeMarks) Result(_, name, data string) { m.results = append(m.results, name+" "+data) }

type rig struct {
	out   *Outcome
	net   *fakeNet
	clock *fakeClock
	marks *fakeMarks
}

func setup(log bool, readings int) *rig {
	r := &rig{net: &fakeNet{}, clock: &fakeClock{}, marks: &fakeMarks{}}
	r.out = Run(r.net, r.clock, r.marks, Config{Log: log, Readings: readings})
	return r
}

func (r *rig) crashAndRestart() {
	r.clock.crash(consumerNode)
	r.net.handlers[consumerNode].(sim.Restarter).Restart()
}

// handedOutNotStored is a time at which reading 1 has left the broker and the consumer is still storing it.
const handedOutNotStored = storeMs - 1

func TestAQueueBrokerForgetsAReadingWhenItHandsItOver(t *testing.T) {
	r := setup(false, 3)
	r.clock.runUntil(handedOutNotStored)
	r.crashAndRestart()
	r.clock.runUntil(1000)
	if slices.Contains(r.out.Stored, 1) {
		t.Fatalf("reading 1 was stored: %v", r.out.Stored)
	}
	if !slices.Equal(Missing(*r.out, 3), []int64{1}) {
		t.Fatalf("missing %v, stored %v", Missing(*r.out, 3), r.out.Stored)
	}
}

func TestALogBrokerKeepsTheReadingSoARestartedConsumerStoresIt(t *testing.T) {
	r := setup(true, 3)
	r.clock.runUntil(handedOutNotStored)
	r.crashAndRestart()
	r.clock.runUntil(1000)
	if len(Missing(*r.out, 3)) != 0 {
		t.Fatalf("missing %v, stored %v", Missing(*r.out, 3), r.out.Stored)
	}
	if r.out.LastOffset != 3 {
		t.Fatalf("committed offset %d, want 3", r.out.LastOffset)
	}
}

func TestTheOffsetIsCommittedOnlyAfterTheReadingIsStored(t *testing.T) {
	r := setup(true, 3)
	r.clock.runUntil(storeMs + commitGapMs - 1)
	if len(r.out.Stored) != 1 || r.out.LastOffset != 0 {
		t.Fatalf("stored %v, committed %d: the commit came early", r.out.Stored, r.out.LastOffset)
	}
	r.clock.runUntil(storeMs + commitGapMs)
	if r.out.LastOffset != 1 {
		t.Fatalf("committed %d after the commit gap, want 1", r.out.LastOffset)
	}
}

func TestACrashBetweenStoringAndCommittingStoresTheReadingAgain(t *testing.T) {
	r := setup(true, 3)
	r.clock.runUntil(storeMs + 1) // stored, commit not yet sent
	r.crashAndRestart()
	r.clock.runUntil(1000)
	if !slices.Equal(Repeated(*r.out), []int64{1}) || len(Missing(*r.out, 3)) != 0 {
		t.Fatalf("stored %v: want reading 1 twice and none missing", r.out.Stored)
	}
}

func TestAReplyFromAnEarlierLifeIsIgnored(t *testing.T) {
	r := setup(true, 3)
	r.crashAndRestart()
	c := r.net.handlers[consumerNode].(*consumer)
	before := len(r.clock.timers)
	c.Receive(brokerNode, fetchResp{Gen: c.gen - 1, ID: 9, Offset: 8})
	if len(r.clock.timers) != before {
		t.Fatal("a reply for an earlier life started work")
	}
}

func TestMissingRepeatedAndDistinct(t *testing.T) {
	o := Outcome{Stored: []int64{1, 3, 3, 5}}
	if got := Missing(o, 5); !slices.Equal(got, []int64{2, 4}) {
		t.Errorf("missing %v", got)
	}
	if got := Repeated(o); !slices.Equal(got, []int64{3}) {
		t.Errorf("repeated %v", got)
	}
	if got := distinct(o.Stored); !slices.Equal(got, []int64{1, 3, 5}) {
		t.Errorf("distinct %v", got)
	}
	if len(Missing(Outcome{}, 0)) != 0 || len(Repeated(Outcome{})) != 0 {
		t.Error("an empty outcome has nothing missing or repeated")
	}
}

func TestStagesAreMarkedOnceEach(t *testing.T) {
	r := setup(true, 2)
	r.clock.runUntil(storeMs + 5)
	r.crashAndRestart()
	r.clock.runUntil(1000)
	if !slices.Equal(r.marks.tags, []string{"produce", "process", "resume", "caught_up"}) {
		t.Fatalf("marks %v", r.marks.tags)
	}
}

func TestSimulatedWorldTheQueueLosesAReadingAndTheLogStoresOneTwice(t *testing.T) {
	without, _ := exampleScenario(exampleConfig(false))
	with, _ := exampleScenario(exampleConfig(true))
	if !slices.Equal(Missing(*without, exampleReadings), []int64{3}) {
		t.Fatalf("queue stored %v", without.Stored)
	}
	if !Correct(*with, exampleReadings) || !slices.Equal(Repeated(*with), []int64{3}) {
		t.Fatalf("log stored %v", with.Stored)
	}
}
