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

// take removes and returns the held messages that match, in the order they were sent.
func (n *holdingNet) take(match func(sent) bool) []sent {
	var got []sent
	n.held = slices.DeleteFunc(n.held, func(s sent) bool {
		if match(s) {
			got = append(got, s)
			return true
		}
		return false
	})
	return got
}

func (n *holdingNet) deliver(s sent) { n.handlers[s.to].Receive(s.from, s.msg) }

func (n *holdingNet) from(name string) []sent {
	return n.take(func(s sent) bool { return s.from == name })
}

func (n *holdingNet) to(name string) []sent { return n.take(func(s sent) bool { return s.to == name }) }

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

func setup(log bool, claims ...Claim) *rig {
	r := &rig{net: &holdingNet{}, clock: &fakeClock{}, marks: &fakeMarker{}}
	r.out = Run(r.net, r.clock, r.marks, Config{Log: log, Claims: claims})
	return r
}

// settle delivers held messages oldest first, until none are left.
func (r *rig) settle() {
	for len(r.net.held) > 0 {
		s := r.net.held[0]
		r.net.held = r.net.held[1:]
		r.net.deliver(s)
	}
}

func TestWithoutALogTwoChecksBeforeAnyClaimReachesTheReplicaBothGetTheBib(t *testing.T) {
	r := setup(false, Claim{At: 0, Bib: 12}, Claim{At: 0, Bib: 12})
	r.clock.runUntil(0)
	for _, s := range r.net.to(replicaNode) {
		r.net.deliver(s) // both lookups find the bib free
	}
	for _, s := range r.net.to(runnerName(0)) {
		r.net.deliver(s)
	}
	for _, s := range r.net.to(runnerName(1)) {
		r.net.deliver(s)
	}
	r.settle()
	if got := r.out.DoublyGranted(); !slices.Equal(got, []int{12}) || len(r.out.Granted()) != 2 {
		t.Fatalf("answers %+v", r.out.Answers)
	}
}

func TestWithoutALogACheckAfterTheReplicaHeardOfTheClaimIsRefused(t *testing.T) {
	r := setup(false, Claim{At: 0, Bib: 12}, Claim{At: 100, Bib: 12})
	r.clock.runUntil(0)
	r.settle() // runner 1 checks, claims, and the primary's news reaches the replica
	r.clock.runUntil(100)
	r.settle()
	if len(r.out.Answers) != 2 || !r.out.Answers[0].Granted || r.out.Answers[1].Granted || len(r.out.DoublyGranted()) != 0 {
		t.Fatalf("answers %+v", r.out.Answers)
	}
}

func TestWithALogTheFirstClaimInLogOrderWinsWhateverTheSendOrder(t *testing.T) {
	r := setup(true, Claim{At: 0, Bib: 12}, Claim{At: 0, Bib: 12})
	r.clock.runUntil(0)
	claims := r.net.to(logNode)
	if len(claims) != 2 || claims[0].from != runnerName(0) {
		t.Fatalf("claims %+v", claims)
	}
	r.net.deliver(claims[1]) // runner 2's claim lands first
	r.net.deliver(claims[0])
	r.settle()
	if len(r.out.Answers) != 2 {
		t.Fatalf("answers %+v", r.out.Answers)
	}
	won := map[int]bool{}
	for _, a := range r.out.Answers {
		won[a.Runner] = a.Granted
	}
	if won[1] != true || won[0] != false {
		t.Fatalf("runner 2 landed first but results are %v", won)
	}
}

func TestWithALogNoClaimGoesToTheReplicaOrThePrimary(t *testing.T) {
	r := setup(true, Claim{At: 0, Bib: 12})
	r.clock.runUntil(0)
	for _, s := range r.net.held {
		if s.to != logNode {
			t.Fatalf("a claim went to %s", s.to)
		}
	}
}

func TestTheLogNumbersEachPartitionFromZeroAndKeepsBibsInTheirOwn(t *testing.T) {
	r := setup(true, Claim{At: 0, Bib: 3}, Claim{At: 0, Bib: 6}, Claim{At: 0, Bib: 4})
	r.clock.runUntil(0)
	for _, s := range r.net.to(logNode) {
		r.net.deliver(s)
	}
	var places []claimResp
	for _, s := range r.net.held {
		places = append(places, s.msg.(claimResp))
	}
	want := []claimResp{{3, true, 0, 0}, {6, true, 0, 1}, {4, true, 1, 0}}
	if !slices.Equal(places, want) {
		t.Fatalf("places %+v, want %+v", places, want)
	}
}

func TestARefusedClaimLeavesTheFirstOwnerInPlace(t *testing.T) {
	r := setup(true, Claim{At: 0, Bib: 5}, Claim{At: 0, Bib: 5}, Claim{At: 0, Bib: 5})
	r.clock.runUntil(0)
	r.settle()
	granted := r.out.Granted()
	if len(granted) != 1 || granted[0].Runner != 0 {
		t.Fatalf("granted %+v", granted)
	}
	if owner := r.net.handlers[logNode].(*partitionLog).owner[5]; owner != 0 {
		t.Fatalf("owner of bib 5 is runner %d", owner)
	}
}

func TestDoublyGrantedNamesEachSharedBibOnce(t *testing.T) {
	o := Outcome{Answers: []Answer{
		{Runner: 0, Bib: 7, Granted: true}, {Runner: 1, Bib: 7, Granted: true}, {Runner: 2, Bib: 7, Granted: true},
		{Runner: 3, Bib: 2, Granted: true}, {Runner: 4, Bib: 2, Granted: false}, {Runner: 5, Bib: 9, Granted: true}, {Runner: 6, Bib: 9, Granted: true},
	}}
	if got := o.DoublyGranted(); !slices.Equal(got, []int{7, 9}) {
		t.Fatalf("got %v", got)
	}
}

func TestEachStageIsMarkedOnce(t *testing.T) {
	r := setup(false, Claim{At: 0, Bib: 1}, Claim{At: 0, Bib: 2})
	r.clock.runUntil(0)
	r.settle()
	if !slices.Equal(r.marks.tags, []string{"claim", "check", "decide", "reply"}) {
		t.Fatalf("marks %v", r.marks.tags)
	}
	r = setup(true, Claim{At: 0, Bib: 1}, Claim{At: 0, Bib: 2})
	r.clock.runUntil(0)
	r.settle()
	if !slices.Equal(r.marks.tags, []string{"claim", "decide", "reply"}) {
		t.Fatalf("marks with a log %v", r.marks.tags)
	}
}

func TestSimulatedWorldTheCheckThenClaimGrantsBothAndTheLogGrantsOne(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleOptions())
	if !slices.Equal(without.DoublyGranted(), []int{exampleBib}) || len(without.Answers) != 2 {
		t.Fatalf("without a log: %+v", without.Answers)
	}
	with, _ := Scenario(exampleSeed, exampleConfig(true), exampleOptions())
	if len(with.DoublyGranted()) != 0 || len(with.Granted()) != 1 || with.Granted()[0].Runner != 0 {
		t.Fatalf("with a log: %+v", with.Answers)
	}
}
