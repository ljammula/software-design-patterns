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

// holdingNet keeps every message until a test delivers it, so a test chooses the arrival order.
type holdingNet struct {
	handlers map[string]sim.Handler
	held     []sent
}

func (n *holdingNet) AddNode(name string, h sim.Handler) {
	if n.handlers == nil {
		n.handlers = map[string]sim.Handler{}
	}
	n.handlers[name] = h
}

func (n *holdingNet) Send(from, to string, msg any) { n.held = append(n.held, sent{from, to, msg}) }

// take removes and returns the held messages to one node, in the order they were sent.
func (n *holdingNet) take(to string) []sent {
	var got []sent
	n.held = slices.DeleteFunc(n.held, func(s sent) bool {
		if s.to == to {
			got = append(got, s)
			return true
		}
		return false
	})
	return got
}

func (n *holdingNet) deliver(s sent) { n.handlers[s.to].Receive(s.from, s.msg) }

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
			c.now = max(c.now, t)
			return
		}
		next := c.timers[0]
		c.timers = c.timers[1:]
		c.now = next.at
		next.fn()
	}
}

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(_, tag string) { m.tags = append(m.tags, tag) }

type rig struct {
	out   *Outcome
	net   *holdingNet
	clock *fakeClock
	marks *fakeMarker
}

func setup(log bool) *rig {
	r := &rig{net: &holdingNet{}, clock: &fakeClock{}, marks: &fakeMarker{}}
	r.out = Run(r.net, r.clock, r.marks, Config{Log: log, Updates: []Update{{At: 0, Price: 15}, {At: 1, Price: 14}}})
	return r
}

// takeWrites removes and returns the held database writes, leaving other messages held.
func (n *holdingNet) takeWrites() []sent {
	var got []sent
	n.held = slices.DeleteFunc(n.held, func(s sent) bool {
		_, ok := s.msg.(dbWrite)
		if ok {
			got = append(got, s)
		}
		return ok
	})
	return got
}

// reorder delivers the writes so the database sees clerk 2 first and the cache sees clerk 1 first.
func (r *rig) reorder() {
	r.clock.runUntil(1)
	db := r.net.takeWrites()
	r.net.deliver(db[1])
	r.net.deliver(db[0])
	for _, s := range r.net.take(cacheNode) {
		r.net.deliver(s)
	}
}

func TestWithoutALogReorderedWritesLeaveTheCacheOnTheOlderPrice(t *testing.T) {
	r := setup(false)
	r.reorder()
	if r.out.DBValue != 15 || r.out.CacheValue != 14 {
		t.Fatalf("database %d, cache %d: want 15 and 14", r.out.DBValue, r.out.CacheValue)
	}
	r.clock.runUntil(settleMs)
	if r.out.Agrees() {
		t.Fatal("the two stores agree although each saw the writes in a different order")
	}
}

func TestWithoutALogEachClerkWritesBothStores(t *testing.T) {
	r := setup(false)
	r.clock.runUntil(1)
	var targets []string
	for _, s := range r.net.held {
		targets = append(targets, s.from+">"+s.to)
	}
	if !slices.Equal(targets, []string{"clerk1>database", "clerk1>cache", "clerk2>database", "clerk2>cache"}) {
		t.Fatalf("sends %v", targets)
	}
}

func TestWithALogClerksWriteOnlyTheDatabase(t *testing.T) {
	r := setup(true)
	r.clock.runUntil(1)
	for _, s := range r.net.held {
		if s.to == cacheNode {
			t.Fatalf("a clerk wrote the cache: %+v", s)
		}
	}
}

// pollOnce has the cache ask the database for changes and carries the answer back.
func (r *rig) pollOnce() {
	r.clock.runUntil(r.clock.now + pollMs)
	for _, s := range r.net.take(dbNode) {
		r.net.deliver(s)
	}
	for _, s := range r.net.take(cacheNode) {
		r.net.deliver(s)
	}
}

func TestWithALogTheCacheFollowsTheDatabaseOrder(t *testing.T) {
	r := setup(true)
	r.clock.runUntil(1)
	db := r.net.takeWrites()
	r.net.deliver(db[1])
	r.net.deliver(db[0])
	r.pollOnce()
	if r.out.DBValue != 15 || r.out.CacheValue != 15 || r.out.CacheApplied != 2 {
		t.Fatalf("database %d, cache %d after %d changes: want 15, 15 and 2", r.out.DBValue, r.out.CacheValue, r.out.CacheApplied)
	}
	r.clock.runUntil(settleMs)
	if !r.out.Agrees() {
		t.Fatal("the cache disagrees with the database after the log was applied")
	}
}

func TestACacheTakesAChangeOnlyWhenItIsTheNextInLine(t *testing.T) {
	r := setup(true)
	r.net.handlers[cacheNode].Receive(dbNode, changes{Events: []change{{Seq: 2, Price: 19}}})
	if r.out.CacheApplied != 0 || r.out.CacheValue != startPrice {
		t.Fatalf("change 2 was taken before change 1: %+v", *r.out)
	}
	r.net.handlers[cacheNode].Receive(dbNode, changes{Events: []change{{Seq: 1, Price: 17}, {Seq: 2, Price: 19}}})
	r.net.handlers[cacheNode].Receive(dbNode, changes{Events: []change{{Seq: 1, Price: 17}}})
	if r.out.CacheApplied != 2 || r.out.CacheValue != 19 {
		t.Fatalf("after a repeat: %+v", *r.out)
	}
}

func TestAPullAsksAfterTheLastChangeApplied(t *testing.T) {
	r := setup(true)
	r.net.handlers[cacheNode].Receive(dbNode, changes{Events: []change{{Seq: 1, Price: 17}}})
	r.clock.runUntil(0)
	var asks []int
	for _, s := range r.net.take(dbNode) {
		if p, ok := s.msg.(pull); ok {
			asks = append(asks, p.After)
		}
	}
	if len(asks) == 0 || asks[len(asks)-1] != 1 {
		t.Fatalf("pulls asked after %v", asks)
	}
}

func TestADatabaseAnswersAPullWithTheChangesAfterThatPoint(t *testing.T) {
	r := setup(true)
	r.clock.runUntil(1)
	for _, s := range r.net.takeWrites() {
		r.net.deliver(s)
	}
	r.net.held = nil
	r.net.deliver(sent{cacheNode, dbNode, pull{After: 1}})
	got := r.net.take(cacheNode)
	if len(got) != 1 || len(got[0].msg.(changes).Events) != 1 || got[0].msg.(changes).Events[0].Seq != 2 {
		t.Fatalf("answer %+v", got)
	}
}

func TestTheStagesAreMarkedOnce(t *testing.T) {
	r := setup(true)
	r.clock.runUntil(1)
	for _, s := range r.net.takeWrites() {
		r.net.deliver(s)
	}
	r.pollOnce()
	r.clock.runUntil(settleMs)
	count := func(tag string) int {
		n := 0
		for _, g := range r.marks.tags {
			if g == tag {
				n++
			}
		}
		return n
	}
	if count("db_commit") != 1 || count("cache_update") != 1 || count("settled") != 1 || count("write") != 1 {
		t.Fatalf("marks %v", r.marks.tags)
	}
}

func TestSimulatedWorldTheDualWriteDisagreesAndTheLogAgrees(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleOptions())
	if without.Agrees() || without.DBValue != 15 || without.CacheValue != 14 {
		t.Fatalf("without a log: %+v", *without)
	}
	with, _ := Scenario(exampleSeed, exampleConfig(true), exampleOptions())
	if !with.Agrees() || with.DBValue != 15 || with.CacheApplied != 2 {
		t.Fatalf("with a log: %+v", *with)
	}
}
