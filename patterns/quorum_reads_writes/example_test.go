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

// fakeNet delivers synchronously and records every send; sends to silent nodes are lost.
type fakeNet struct {
	names      []string
	handlers   []sim.Handler
	silent     []string
	dropWrites []string
	sends      []sent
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
	if _, ok := msg.(writeReq); ok && slices.Contains(n.dropWrites, to) {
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

// runUntil fires every timer due at or before t, earliest first.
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

func setup(cfg Config, silent ...string) (*Outcome, *fakeNet, *fakeClock, *fakeMarker) {
	n, c, m := &fakeNet{silent: silent}, &fakeClock{}, &fakeMarker{}
	return Run(n, c, m, cfg), n, c, m
}

func TestReadTakesNewestVersionWhateverTheReplyOrder(t *testing.T) {
	// Only r3 receives the write, and the reader asks r3 last, so the newest reply comes last.
	n, c, m := &fakeNet{dropWrites: []string{"r1", "r2"}}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, Config{N: 3, W: 1, R: 3})
	c.runUntil(readAtMs + 1)
	if !out.ReadDone || out.Value != "on" || out.Version != 2 {
		t.Fatalf("got %+v, want the version 2 value", *out)
	}
}

func TestReadWaitsForRReplies(t *testing.T) {
	// r1 and r2 never answer, so one reply is short of R=2.
	out, _, c, m := setup(Config{N: 3, W: 3, R: 2}, "r1", "r2")
	c.runUntil(readAtMs + 1)
	if out.ReadDone || slices.Contains(m.tags, "reader:read_resolved") {
		t.Fatalf("read finished on one reply: %+v", *out)
	}
}

func TestWriteAckedOnlyAfterWAcks(t *testing.T) {
	out, _, c, m := setup(Config{N: 3, W: 2, R: 2}, "r2", "r3")
	c.runUntil(timeoutMs - 1)
	if out.WriteAcked || slices.Contains(m.tags, "writer:write_acked") {
		t.Fatalf("write acknowledged with 1 of 2 acks: %+v", *out)
	}
	out2, _, c2, m2 := setup(Config{N: 3, W: 2, R: 2})
	c2.runUntil(timeoutMs - 1)
	if !out2.WriteAcked || !slices.Contains(m2.tags, "writer:write_acked") {
		t.Fatalf("write not acknowledged with both acks: %+v", *out2)
	}
}

func TestWriteIsSentToAllReplicasWhateverW(t *testing.T) {
	_, n, c, _ := setup(Config{N: 3, W: 1, R: 1})
	c.runUntil(0)
	var targets []string
	for _, s := range n.sends {
		if _, ok := s.msg.(writeReq); ok {
			targets = append(targets, s.to)
		}
	}
	if !slices.Equal(targets, []string{"r1", "r2", "r3"}) {
		t.Fatalf("write sent to %v", targets)
	}
}

func TestTimeoutYieldsUnavailable(t *testing.T) {
	out, _, c, _ := setup(Config{N: 3, W: 2, R: 2}, "r1", "r2", "r3")
	c.runUntil(readAtMs + 2*timeoutMs)
	if out.WriteAcked || out.ReadDone {
		t.Fatalf("operations reported success with every replica silent: %+v", *out)
	}
}

func TestLateReplyAfterTimeoutIsIgnored(t *testing.T) {
	out, n, c, _ := setup(Config{N: 3, W: 2, R: 2}, "r1", "r2", "r3")
	c.runUntil(readAtMs + 2*timeoutMs)
	n.silent = nil
	n.handlers[slices.Index(n.names, "reader")].Receive("r3", readResp{ID: 1, Value: "off", Version: 1})
	if out.ReadDone {
		t.Fatal("a reply after the timeout completed the read")
	}
}

func TestSimulatedWorldStaleWithoutQuorumsFreshWith(t *testing.T) {
	without, _ := Scenario(exampleSeed, Config{N: 3, W: 1, R: 1})
	if !without.ReadDone || without.Value != "off" || without.Version != 1 {
		t.Fatalf("without quorums: %+v, want the stale value", *without)
	}
	with, _ := Scenario(exampleSeed, Config{N: 3, W: 2, R: 2})
	if !with.ReadDone || with.Value != "on" || with.Version != 2 {
		t.Fatalf("with quorums: %+v, want the new value", *with)
	}
}

func TestSweepOfConfigsOnTheScenario(t *testing.T) {
	for w := 1; w <= 3; w++ {
		for r := 1; r <= 3; r++ {
			out, _ := Scenario(exampleSeed, Config{N: 3, W: w, R: r})
			// The guarantee covers an acknowledged write and a completed read.
			if w+r > 3 && out.WriteAcked && out.ReadDone && out.Version != 2 {
				t.Errorf("W=%d R=%d: acknowledged write, completed read, stale: %+v", w, r, *out)
			}
		}
	}
	cases := []struct {
		cfg         Config
		acked, done bool
		version     int64
	}{
		{Config{3, 1, 1}, true, true, 1},   // W+R=2: no overlap, the first reply is lagging r3: stale
		{Config{3, 1, 2}, true, true, 2},   // W+R=3: no guarantee; here r2 happens to hold the write
		{Config{3, 1, 3}, true, false, 0},  // r1 is unreachable, so three replies never arrive
		{Config{3, 2, 1}, true, true, 1},   // W+R=3: no guarantee; the first reply is lagging r3: stale
		{Config{3, 2, 2}, true, true, 2},   // W+R=4: overlap, fresh
		{Config{3, 2, 3}, true, false, 0},  // r1 is unreachable: the read cannot complete
		{Config{3, 3, 1}, false, true, 1},  // r3 acknowledges too late: the write is not done
		{Config{3, 3, 2}, false, true, 2},  // not acknowledged, yet visible to a read that meets r2
		{Config{3, 3, 3}, false, false, 0}, // neither completes under these faults
	}
	for _, c := range cases {
		out, _ := Scenario(exampleSeed, c.cfg)
		if out.WriteAcked != c.acked || out.ReadDone != c.done || out.Version != c.version {
			t.Errorf("%+v: got %+v", c.cfg, *out)
		}
	}
}
