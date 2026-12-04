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
	c.runUntil(cfg.ReadAtMs)
	return out, n, c, m
}

func TestCheckRedirectsToTheLeaderWhenTheCopyIsBehind(t *testing.T) {
	out, n, _, m := setup(Config{ReadFrom: follower2, ReadAtMs: 40, CheckOwnWrite: true}, follower2)
	if !out.ReadDone || out.Version != 2 || out.Value != newStop || out.AnsweredBy != leader || !out.Redirected {
		t.Fatalf("got %+v, want the leader's version 2", *out)
	}
	if !slices.Contains(m.tags, "parent:read_redirected") {
		t.Fatalf("no redirect mark: %v", m.tags)
	}
	reads := 0
	for _, s := range n.sends {
		if _, ok := s.msg.(readReq); ok {
			reads++
		}
	}
	if reads != 2 {
		t.Fatalf("%d read requests, want 2", reads)
	}
}

func TestWithoutTheCheckAStaleAnswerIsKept(t *testing.T) {
	out, _, _, _ := setup(Config{ReadFrom: follower2, ReadAtMs: 40}, follower2)
	if !out.ReadDone || out.Version != 1 || out.Redirected {
		t.Fatalf("got %+v, want the stale version 1 kept", *out)
	}
}

func TestAFreshCopyIsAcceptedWithoutAskingTheLeader(t *testing.T) {
	out, n, _, _ := setup(Config{ReadFrom: follower3, ReadAtMs: 40, CheckOwnWrite: true})
	if out.Version != 2 || out.Redirected || out.AnsweredBy != follower3 {
		t.Fatalf("got %+v", *out)
	}
	for _, s := range n.sends {
		if _, ok := s.msg.(readReq); ok && s.to == leader {
			t.Fatal("the leader was asked although r3 was fresh")
		}
	}
}

func TestAnAnswerNewerThanTheClientsOwnVersionIsKept(t *testing.T) {
	// another writer got version 3 onto r2; the parent's own acknowledged version is 2
	n := &fakeNet{}
	c := &client{net: n, mark: &fakeMarker{}, cfg: Config{ReadFrom: follower2, CheckOwnWrite: true}, out: &Outcome{}, last: 2}
	c.Receive(follower2, readResp{Value: "Pine St", Version: 3})
	if !c.out.ReadDone || c.out.Version != 3 || c.out.Redirected || len(n.sends) != 0 {
		t.Fatalf("got %+v, want version 3 kept", *c.out)
	}
}

func TestTheLeaderNumbersEachChangeAndAcknowledgesIt(t *testing.T) {
	out, _, _, m := setup(Config{ReadFrom: leader, ReadAtMs: 40})
	if !out.WriteAcked || out.WrittenVersion != 2 || !slices.Contains(m.tags, "parent:write_acked") {
		t.Fatalf("got %+v %v", *out, m.tags)
	}
}

func TestAFollowerIgnoresACopyOlderThanItsOwn(t *testing.T) {
	r := &replica{name: follower2, net: &fakeNet{}, value: "Pine St", version: 3}
	r.Receive(leader, copyReq{Value: oldStop, Version: 2})
	if r.version != 3 || r.value != "Pine St" {
		t.Fatalf("an older copy replaced a newer one: %+v", *r)
	}
}

func TestSimulatedWorldStaleWithoutTheCheckFreshWith(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleFaults(), exampleEndMs)
	if !without.ReadDone || without.Version != 1 || without.AnsweredBy != follower2 {
		t.Fatalf("without the check: %+v, want the stale version", *without)
	}
	with, w := Scenario(exampleSeed, exampleConfig(true), exampleFaults(), exampleEndMs)
	if !with.ReadDone || with.Version != 2 || with.AnsweredBy != leader || !with.Redirected {
		t.Fatalf("with the check: %+v, want the leader's version", *with)
	}
	if w.Metrics.Get("messages") <= 6 {
		t.Fatal("the check cost no extra messages")
	}
}

type sink struct{}

func (sink) Receive(string, any) {}

func TestAReadIssuedBeforeTheAcknowledgementStillEnforcesTheWrite(t *testing.T) {
	n := &fakeNet{}
	n.AddNode(leader, sink{}) // the leader has not answered yet: no acknowledgement
	n.AddNode(follower2, sink{})
	c := &client{net: n, mark: &fakeMarker{}, cfg: Config{ReadFrom: follower2, CheckOwnWrite: true}, out: &Outcome{}}
	n.AddNode(clientNode, c)
	c.change()
	c.reload()
	c.Receive(follower2, readResp{Value: oldStop, Version: firstVer})
	if c.out.ReadDone || !c.out.Redirected {
		t.Fatalf("a stale answer was accepted before the acknowledgement: %+v", *c.out)
	}
}
