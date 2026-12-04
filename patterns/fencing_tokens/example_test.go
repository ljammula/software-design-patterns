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

// fakeNet records every send and delivers nothing; tests call handlers directly.
type fakeNet struct {
	handlers map[string]sim.Handler
	sends    []sent
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	if n.handlers == nil {
		n.handlers = map[string]sim.Handler{}
	}
	n.handlers[name] = h
}

func (n *fakeNet) Send(from, to string, msg any) { n.sends = append(n.sends, sent{from, to, msg}) }

type timer struct {
	at int64
	fn func()
}

// fakeClock has one reading for every node and runs timers in time order when told to.
type fakeClock struct {
	now    int64
	timers []timer
}

func (c *fakeClock) NodeNow(string) int64 { return c.now }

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

func grantsTo(n *fakeNet) []sent {
	var out []sent
	for _, s := range n.sends {
		if _, ok := s.msg.(grant); ok {
			out = append(out, s)
		}
	}
	return out
}

func TestLockServiceNumbersGrantsAndWaitsForTheLeaseToEnd(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	Run(n, c, m, Config{})
	l := n.handlers[lockService]
	l.Receive(firstHolder, acquire{})
	l.Receive(secondHolder, acquire{})
	g := grantsTo(n)
	if len(g) != 1 || g[0].to != firstHolder || g[0].msg.(grant).Token != 1 {
		t.Fatalf("after two requests: %+v", g)
	}
	c.runUntil(leaseMs - 1)
	if len(grantsTo(n)) != 1 {
		t.Fatal("the second grant went out before the first lease ended")
	}
	c.runUntil(leaseMs)
	g = grantsTo(n)
	if len(g) != 2 || g[1].to != secondHolder || g[1].msg.(grant).Token != 2 {
		t.Fatalf("after the lease ended: %+v", g)
	}
}

func TestHolderThatFindsItsLeaseOverDoesNotWrite(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	Run(n, c, m, Config{})
	h := n.handlers[firstHolder]
	c.runUntil(0) // editor-a's request goes out at time 0
	c.now = 95
	h.Receive(lockService, grant{Token: 1}) // the grant arrives late: the lease, counted from the request, ends at 100
	c.runUntil(95 + checkAfterMs)
	c.runUntil(500)
	for _, s := range n.sends {
		if _, ok := s.msg.(write); ok {
			t.Fatalf("a holder wrote after its lease ended: %+v", s)
		}
	}
}

func TestHolderWithAValidLeaseWritesWithItsToken(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	Run(n, c, m, Config{})
	c.runUntil(0)
	n.handlers[firstHolder].Receive(lockService, grant{Token: 7})
	c.runUntil(checkAfterMs + prepareMs)
	var writes []write
	for _, s := range n.sends {
		if w, ok := s.msg.(write); ok {
			writes = append(writes, w)
		}
	}
	if len(writes) != 1 || writes[0] != (write{Holder: firstHolder, Token: 7}) {
		t.Fatalf("writes: %+v", writes)
	}
	if !slices.Contains(m.tags, "editor-a:write_sent") {
		t.Fatalf("marks: %v", m.tags)
	}
}

func TestStorageWithFencingRefusesALowerTokenOnly(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, Config{Fence: true})
	s := n.handlers[storageServer]
	for _, tok := range []int64{2, 1, 2, 3} {
		s.Receive("x", write{Holder: "h", Token: tok})
	}
	var got []int64
	for _, a := range out.Applied {
		got = append(got, a.Token)
	}
	if !slices.Equal(got, []int64{2, 2, 3}) || out.Rejected != 1 {
		t.Fatalf("applied %v, rejected %d", got, out.Rejected)
	}
	if out.TokenBytes != 3*tokenBytes {
		t.Fatalf("token bytes %d", out.TokenBytes)
	}
	if !slices.Contains(m.tags, "store:write_rejected") || !slices.Contains(m.tags, "store:write_applied") {
		t.Fatalf("marks: %v", m.tags)
	}
}

func TestStorageWithoutFencingAppliesEveryWriteInArrivalOrder(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, Config{})
	s := n.handlers[storageServer]
	s.Receive("x", write{Holder: "b", Token: 2})
	s.Receive("x", write{Holder: "a", Token: 1})
	if len(out.Applied) != 2 || out.Rejected != 0 || out.TokenBytes != 0 || out.Applied[1].Holder != "a" {
		t.Fatalf("outcome %+v", *out)
	}
}

func TestSimulatedWorldExpiredHolderOverwritesWithoutFencingOnly(t *testing.T) {
	without, _ := Scenario(exampleSeed, Config{})
	if Correct(*without) || without.Applied[len(without.Applied)-1].Holder != firstHolder {
		t.Fatalf("without fencing: %+v, want the expired holder's write last", *without)
	}
	with, _ := Scenario(exampleSeed, Config{Fence: true})
	if !Correct(*with) || with.Rejected != 1 || with.Applied[len(with.Applied)-1].Holder != secondHolder {
		t.Fatalf("with fencing: %+v, want the newer holder's write kept and one refusal", *with)
	}
}

func TestShortFreezeLeavesBothArmsCorrect(t *testing.T) {
	w := sim.NewWorld(1, sim.Options{DelayLo: 5, DelayHi: 5, Faults: []sim.Fault{sim.Pause(firstHolder, 30, 60)}})
	out := Run(w, w, w.Log, Config{})
	w.Run(1000)
	if !Correct(*out) || len(out.Applied) != 2 {
		t.Fatalf("a freeze inside the lease broke the order: %+v", *out)
	}
}

func TestStorageRecordsEachWriteWithItsGrantAndApplyTime(t *testing.T) {
	out, _ := Scenario(exampleSeed, Config{})
	if len(out.Grants) != 2 || len(out.Applied) != 2 {
		t.Fatalf("grants %+v applied %+v", out.Grants, out.Applied)
	}
	b, a := out.Applied[0], out.Applied[1]
	if b.Holder != secondHolder || b.GrantedAt != out.Grants[1].At || b.LeaseEnd != out.Grants[1].Expires || b.At != 150 {
		t.Errorf("first applied write: %+v", b)
	}
	if a.Holder != firstHolder || a.LeaseEnd != 105 || a.At != 335 {
		t.Errorf("second applied write: %+v, want editor-a applied at 335 after its lease ended at 105", a)
	}
}
