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

// fakeNet queues every send; flush delivers them first in, first out until none are left.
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

// fakeClock runs timers in time order when told to.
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

func TestACheckingHutRedirectsARowItGaveUpButAPlainHutAnswers(t *testing.T) {
	for _, check := range []bool{true, false} {
		out, _, c, _ := setup(exampleConfig(check))
		c.runUntil(140) // the move at 100 has finished; the read at 140 uses the old map
		stale := NonOwnerAnswers(*out)
		if check && (stale != 0 || out.Redirects == 0) {
			t.Fatalf("checking hut: %d non-owner answers, %d redirects", stale, out.Redirects)
		}
		if !check && (stale == 0 || out.Redirects != 0) {
			t.Fatalf("plain hut: %d non-owner answers, %d redirects", stale, out.Redirects)
		}
	}
}

func TestMoveHandsTheRecordsToTheNewHutAndPublishesTheNewMap(t *testing.T) {
	_, n, c, m := setup(exampleConfig(true))
	c.runUntil(130)
	var gotHandoff, gotMoved bool
	for _, s := range n.log {
		if h, ok := s.msg.(handoff); ok && s.from == "hut-2" && s.to == "hut-3" && h.Map.Version == 2 && h.Row == 1 {
			gotHandoff = true
		}
		if mv, ok := s.msg.(moved); ok && s.from == "hut-3" && s.to == placement && mv.Map.Owner[1] == "hut-3" {
			gotMoved = true
		}
	}
	if !gotHandoff || !gotMoved {
		t.Fatalf("handoff %v, moved %v", gotHandoff, gotMoved)
	}
	if !slices.Contains(m.tags, "placement:move") || !slices.Contains(m.tags, "placement:moved") {
		t.Fatalf("marks %v", m.tags)
	}
}

func TestRedirectUpdatesTheAppsMapAndTheRetryGoesToTheNewOwner(t *testing.T) {
	out, n, c, _ := setup(exampleConfig(true))
	c.runUntil(140 + retryMs)
	var to []string
	for _, s := range n.log {
		if _, ok := s.msg.(readReq); ok && s.from == app {
			to = append(to, s.to)
		}
	}
	if out.Redirects == 0 || len(to) < 2 || to[len(to)-2] != "hut-2" || to[len(to)-1] != "hut-3" {
		t.Fatalf("the read at 140 went to %v", to)
	}
}

func TestAnOlderMapInARedirectDoesNotRollBackTheApp(t *testing.T) {
	cl := &client{cache: shardMap{Version: 3}}
	cl.learn(shardMap{Version: 2, Owner: [rows]string{"x", "y", "z"}})
	if cl.cache.Version != 3 || cl.cache.Owner[1] != "" {
		t.Fatalf("cache %+v", cl.cache)
	}
	cl.learn(shardMap{Version: 4, Owner: [rows]string{"a", "b", "c"}})
	if cl.cache.Version != 4 || cl.cache.Owner[1] != "b" {
		t.Fatalf("cache %+v", cl.cache)
	}
}

func TestTheAppGivesUpAfterMaxTries(t *testing.T) {
	// hut-2 gives the row up but the handoff never reaches hut-3, so no hut can answer
	out, n, c, _ := setup(Config{Check: true, Reads: 1, ReadFirst: 5, ReadEvery: 50, RefreshEvery: 1000, WriteAt: 900})
	n.handlers["hut-2"].Receive("test", release{Row: movedRow, Map: initialMap().moved(movedRow, "hut-3")})
	n.queue = nil // the handoff is lost
	c.runUntil(500)
	tries := 0
	for _, s := range n.log {
		if _, ok := s.msg.(readReq); ok {
			tries++
		}
	}
	if tries != maxTries || len(out.Reads) != 0 {
		t.Fatalf("%d tries, %d answers", tries, len(out.Reads))
	}
}

func TestMarksFollowTheMove(t *testing.T) {
	_, _, c, m := setup(exampleConfig(true))
	c.runUntil(400)
	for _, want := range []string{"placement:move", "placement:moved", "hut-2:old_owner_asked", "app:read_resolved"} {
		if !slices.Contains(m.tags, want) {
			t.Errorf("no mark %s in %v", want, m.tags)
		}
	}
	if i, j := slices.Index(m.tags, "placement:moved"), slices.Index(m.tags, "app:read_resolved"); i > j {
		t.Errorf("read_resolved came before moved: %v", m.tags)
	}
}

func TestNoMoveMeansNoMarksAndNoViolation(t *testing.T) {
	cfg := exampleConfig(false)
	cfg.Move = false
	out, _, c, m := setup(cfg)
	c.runUntil(500)
	if NonOwnerAnswers(*out) != 0 || len(m.tags) != 0 || len(out.Reads) != cfg.Reads {
		t.Fatalf("answers %d, marks %v, reads %d", NonOwnerAnswers(*out), m.tags, len(out.Reads))
	}
}

func TestNonOwnerAnswersFollowsTheLedger(t *testing.T) {
	ev := func(at int64, kind, node string) Event { return Event{At: at, Kind: kind, Node: node, Row: 1} }
	cases := []struct {
		name   string
		events []Event
		want   int
	}{
		{"owner answers", []Event{ev(0, evGain, "a"), ev(5, evAnswer, "a")}, 0},
		{"answer after losing", []Event{ev(0, evGain, "a"), ev(5, evLose, "a"), ev(6, evAnswer, "a")}, 1},
		{"answer before gaining", []Event{ev(0, evGain, "a"), ev(1, evLose, "a"), ev(2, evAnswer, "b"), ev(3, evGain, "b"), ev(4, evAnswer, "b")}, 1},
		{"another row", []Event{{Kind: evGain, Node: "a", Row: 0}, {Kind: evAnswer, Node: "a", Row: 1}}, 1},
		{"empty", nil, 0},
	}
	for _, tc := range cases {
		if got := NonOwnerAnswers(Outcome{Events: tc.events}); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestStaleReadsCountsOnlyReadsSentAfterTheAcknowledgedBooking(t *testing.T) {
	o := Outcome{WriteAcked: true, WriteAckedAt: 100, Reads: []ReadRecord{
		{SentAt: 90, Rec: record{Version: 1}}, {SentAt: 120, Rec: record{Version: 1}}, {SentAt: 130, Rec: record{Version: 2}},
	}}
	if got := StaleReads(o); got != 1 {
		t.Fatalf("stale reads %d, want 1", got)
	}
	o.WriteAcked = false
	if StaleReads(o) != 0 {
		t.Fatal("stale reads counted without an acknowledged booking")
	}
}

func TestSimulatedWorldPlainHutsAnswerWrongAndCheckingHutsDoNot(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), nil)
	with, _ := Scenario(exampleSeed, exampleConfig(true), nil)
	if NonOwnerAnswers(*without) != 3 || StaleReads(*without) != 2 {
		t.Fatalf("without: %d non-owner, %d stale", NonOwnerAnswers(*without), StaleReads(*without))
	}
	if NonOwnerAnswers(*with) != 0 || StaleReads(*with) != 0 || len(with.Reads) != with.Attempted {
		t.Fatalf("with: %d non-owner, %d stale, %d of %d answered", NonOwnerAnswers(*with), StaleReads(*with), len(with.Reads), with.Attempted)
	}
}
