package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously and records every send; lose says which messages never arrive.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	lose     func(msg any) bool
	sent     []any
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sent = append(n.sent, msg)
	if n.lose != nil && n.lose(msg) {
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

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func lost[T any](msg any) bool {
	_, ok := msg.(T)
	return ok
}

func setup(cfg Config, sc Scenario, lose func(any) bool) (*Outcome, *fakeNet, *fakeClock, *fakeMarker) {
	n, c, m := &fakeNet{lose: lose}, &fakeClock{}, &fakeMarker{}
	return Run(n, c, m, cfg, sc, 60), n, c, m
}

func lastRead(o *Outcome) Read { return o.Reads[len(o.Reads)-1] }

func TestWithoutLeaseAnInvalidationMakesTheDisplayFetchTheNewLimit(t *testing.T) {
	out, _, c, _ := setup(Config{}, Scenario{WriteAt: 225}, nil)
	c.runUntil(1000)
	if out.AckAt != 225 || out.Applied != 225 {
		t.Fatalf("answer at %d, applied at %d, want both 225", out.AckAt, out.Applied)
	}
	r := out.Reads[10] // started at 500
	if !r.Done || r.Version != newVersion || r.Value != 60 {
		t.Fatalf("read after the change: %+v", r)
	}
}

func TestWithoutLeaseALostInvalidationLeavesTheOldLimitForever(t *testing.T) {
	out, _, c, _ := setup(Config{}, Scenario{WriteAt: 225}, lost[invalidate])
	c.runUntil(lastReadMs + 1)
	reads, stale, none := AfterAck(*out)
	if reads == 0 || stale != reads || none != 0 {
		t.Fatalf("reads %d, stale %d, no answer %d: every read after the change "+
			"should show the old limit", reads, stale, none)
	}
	if r := lastRead(out); r.Value != oldLimit {
		t.Fatalf("last read %+v", r)
	}
}

func TestWithLeaseALostInvalidationDelaysTheChangeUntilTheLeaseHasRunOut(t *testing.T) {
	out, _, c, _ := setup(Config{Lease: true, AllowanceMs: 150}, Scenario{WriteAt: 225}, lost[invalidate])
	c.runUntil(lastReadMs + 1)
	if want := int64(termMs + 150); out.Applied != want || out.AckAt != want {
		t.Fatalf("applied at %d, answered at %d, want both %d (lease granted at "+
			"0 plus term plus allowance)", out.Applied, out.AckAt, want)
	}
	if _, stale, _ := AfterAck(*out); stale != 0 {
		t.Fatalf("%d stale reads after the answer", stale)
	}
	if r := lastRead(out); r.Version != newVersion {
		t.Fatalf("last read %+v", r)
	}
}

func TestWithLeaseAnAnsweredInvalidationLetsTheChangeThroughAtOnce(t *testing.T) {
	out, _, c, _ := setup(Config{Lease: true, AllowanceMs: 150}, Scenario{WriteAt: 225}, nil)
	c.runUntil(1000)
	if out.Applied != 225 {
		t.Fatalf("applied at %d, want 225: the display gave its copy up, so "+
			"nothing needed waiting for", out.Applied)
	}
}

func TestWithLeaseAChangeWithNoLeaseholderNeedsNoWait(t *testing.T) {
	out, _, c, _ := setup(Config{Lease: true}, Scenario{WriteAt: 225}, lost[fetch])
	c.runUntil(lastReadMs + 1)
	if out.Applied != out.SentAt {
		t.Fatalf("applied at %d, sent at %d", out.Applied, out.SentAt)
	}
}

func TestTheServerDeniesAFetchWhileAChangeWaits(t *testing.T) {
	out, n, c, _ := setup(Config{Lease: true, AllowanceMs: 150}, Scenario{WriteAt: 100}, lost[invalidate])
	c.runUntil(termMs) // the display's copy ends at 1000, the lease at 1150, so the change still waits
	if !slices.ContainsFunc(n.sent, func(m any) bool { _, ok := m.(deny); return ok }) {
		t.Fatal("the server never denied a fetch")
	}
	if r := out.Reads[termMs/readEveryMs]; r.Done {
		t.Fatalf("the read the server denied was answered: %+v", r)
	}
	if out.Applied != 0 {
		t.Fatalf("the change was applied at %d, before the lease ran out", out.Applied)
	}
}

func TestADisplayIgnoresACopyOlderThanOneThatWasWithdrawn(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := &Outcome{Reads: []Read{{Start: 0}}}
	b := &board{net: n, clock: c, mark: m, out: out, sentAt: make([]int64, 1)}
	n.AddNode(server, &fakeServer{})
	n.AddNode(display, b)
	b.Receive(server, invalidate{Version: 2})
	b.Receive(server, grant{Read: 0, Value: 80, Version: 1, TermMs: termMs})
	if b.have || out.Reads[0].Done {
		t.Fatalf("an older copy was installed: %+v", *b)
	}
}

// fakeServer swallows what the display sends.
type fakeServer struct{}

func (fakeServer) Receive(string, any) {}

func TestALeaseIsCountedFromWhenTheRequestLeft(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{now: 400}, &fakeMarker{}
	out := &Outcome{Reads: []Read{{Start: 400}}}
	b := &board{net: n, clock: c, mark: m, out: out, sentAt: []int64{400}}
	b.Receive(server, grant{Read: 0, Value: 80, Version: 1, TermMs: termMs}) // the reply arrives 40 ms later
	c.now = 440
	if b.expires != 400+termMs {
		t.Fatalf("lease ends at %d, want %d: it starts when the request left, "+
			"not when the reply arrived", b.expires, 400+termMs)
	}
}

func TestADisplayWithASlowClockKeepsACopyLongerThanTheTerm(t *testing.T) {
	c := &fakeClock{}
	b := &board{clock: c, slow: 100}
	c.now = 900
	if got := b.ownNow(); got != 810 {
		t.Fatalf("own reading %d at true time 900 with 100 per thousand lost, want 810", got)
	}
}

func TestSimulatedWorldOldLimitStaysWithoutALeaseAndNeverAfterOne(t *testing.T) {
	without, _ := Simulate(exampleSeed, Config{}, exampleScenario, exampleFaults(), exampleEnd, 0)
	with, _ := Simulate(exampleSeed, Config{Lease: true, AllowanceMs: 150}, exampleScenario, exampleFaults(), exampleEnd, 0)
	reads, stale, _ := AfterAck(*without)
	if reads == 0 || stale != reads {
		t.Fatalf("without leases: %d reads after the answer, %d stale", reads, stale)
	}
	if reads, stale, _ := AfterAck(*with); reads == 0 || stale != 0 {
		t.Fatalf("with leases: %d reads after the answer, %d stale", reads, stale)
	}
	if with.AckAt <= without.AckAt+int64(termMs/2) {
		t.Fatalf("answers at %d with and %d without: the lease should delay the answer", with.AckAt, without.AckAt)
	}
}

func TestSimulatedWorldTooSmallAnAllowanceLetsASlowClockShowTheOldLimit(t *testing.T) {
	short, _ := Simulate(exampleSeed, Config{Lease: true, AllowanceMs: 0}, exampleScenario, exampleFaults(), exampleEnd, 0)
	if Correct(*short) {
		t.Fatalf("no allowance and a clock losing 100 per thousand still read correctly: %+v", short.Reads)
	}
	enough, _ := Simulate(exampleSeed, Config{Lease: true, AllowanceMs: 150}, exampleScenario, exampleFaults(), exampleEnd, 0)
	if !Correct(*enough) {
		t.Fatalf("an allowance of 150 ms was not enough: %+v", enough.Reads)
	}
}
