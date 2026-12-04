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

// fakeNet delivers synchronously and records every send; sends to a silent node are lost.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	silent   []string
	sends    []sent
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

func setup(cfg Config, silent ...string) (*Outcome, *fakeNet, *fakeClock, *fakeMarker) {
	n, c, m := &fakeNet{silent: silent}, &fakeClock{}, &fakeMarker{}
	return Run(n, c, m, cfg), n, c, m
}

func callsTo(n *fakeNet, to string) int {
	count := 0
	for _, s := range n.sends {
		if _, ok := s.msg.(callReq); ok && s.to == to {
			count++
		}
	}
	return count
}

func TestWithoutHedgingEachLookupIsAskedOnce(t *testing.T) {
	out, n, c, _ := setup(Config{Seed: 1, K: 3, Requests: 1})
	c.runUntil(1000)
	if out.Calls != 3 || out.Hedges != 0 || callsTo(n, serverB) != 0 || len(out.LatenciesMs) != 1 {
		t.Fatalf("%+v, %d calls to the second server", *out, callsTo(n, serverB))
	}
}

func TestHedgeWaitsForTheUsualP95ThenAsksTheOtherServer(t *testing.T) {
	// replica-a never answers, so every lookup is still waiting when the delay ends.
	out, n, c, m := setup(Config{Seed: 1, K: 2, Requests: 1, Hedge: true}, serverA)
	c.runUntil(UsualP95Ms())
	if out.Hedges != 0 || callsTo(n, serverB) != 0 {
		t.Fatalf("hedged before the lookup outlasted the delay: %+v", *out)
	}
	c.runUntil(UsualP95Ms() + 1 + netHiMs)
	if out.Hedges != 2 || callsTo(n, serverB) != 2 || !slices.Contains(m.tags, "planner:hedge") {
		t.Fatalf("no second copies at the delay: %+v", *out)
	}
}

func TestFirstReplyWinsAndTheLateCopyIsIgnored(t *testing.T) {
	out, _, c, _ := setup(Config{Seed: 1, K: 1, Requests: 1, Hedge: true, Stalled: []int64{0}})
	c.runUntil(2000)
	if len(out.LatenciesMs) != 1 {
		t.Fatalf("page finished %d times", len(out.LatenciesMs))
	}
	if got := out.LatenciesMs[0]; got >= slowLoMs {
		t.Fatalf("page waited %d ms for the stalled copy", got)
	}
}

func TestAnAnsweredLookupIsNotHedged(t *testing.T) {
	// The fake network has no delay, so a healthy lookup answers after its work time, below the p95.
	out, _, c, _ := setup(Config{Seed: 1, K: 4, Requests: 1, Hedge: true})
	c.runUntil(1000)
	if out.Hedges != 0 {
		t.Fatalf("hedged %d healthy lookups", out.Hedges)
	}
}

func TestUsualP95IsTheSmallestDelayFiveInHundredOutlast(t *testing.T) {
	over := func(limit int64) (above, total int64) {
		for a := int64(netLoMs); a <= netHiMs; a++ {
			for w := int64(normalLoMs); w <= normalHiMs; w++ {
				for b := int64(netLoMs); b <= netHiMs; b++ {
					total++
					if a+w+b > limit {
						above++
					}
				}
			}
		}
		return above, total
	}
	h := UsualP95Ms()
	if above, total := over(h); above*100 > 5*total {
		t.Fatalf("%d of %d outlast %d ms", above, total, h)
	}
	if above, total := over(h - 1); above*100 <= 5*total {
		t.Fatalf("one millisecond less still satisfies: %d of %d outlast %d ms", above, total, h-1)
	}
}

func TestTransitIsHashedPerMessageAndSameForBothArms(t *testing.T) {
	seen := map[int64]bool{}
	for id := int64(0); id < 500; id++ {
		d := transitMs(1, id, 0, saltOut)
		if d < netLoMs || d > netHiMs {
			t.Fatalf("transit %d ms", d)
		}
		seen[d] = true
		if d != transitMs(1, id, 0, saltOut) {
			t.Fatal("transit is not repeatable")
		}
	}
	if len(seen) != netHiMs-netLoMs+1 {
		t.Fatalf("transit took %d distinct values", len(seen))
	}
	if transitMs(1, 3, 0, saltOut) == transitMs(1, 3, 0, saltBack) && transitMs(1, 4, 0, saltOut) == transitMs(1, 4, 0, saltBack) &&
		transitMs(1, 5, 0, saltOut) == transitMs(1, 5, 0, saltBack) && transitMs(1, 6, 0, saltOut) == transitMs(1, 6, 0, saltBack) {
		t.Fatal("the two directions share one draw")
	}
	cfg := Config{Seed: 9, K: 5, Requests: 40}
	without, _ := Scenario(cfg)
	cfg.Hedge = true
	with, _ := Scenario(cfg)
	// A page with no second copy sent has the same latency in both arms.
	same := 0
	for i := range without.LatenciesMs {
		if without.LatenciesMs[i] == with.LatenciesMs[i] {
			same++
		}
	}
	if same < 25 {
		t.Fatalf("only %d of 40 pages saw the same latency in both arms", same)
	}
}

func TestWorkMsFollowsTheSlowShareAndTheCopy(t *testing.T) {
	slow := 0
	for id := int64(0); id < 2000; id++ {
		if workMs(1, id, 0, 100, false) >= slowLoMs {
			slow++
		}
		if ms := workMs(1, id, 0, 0, false); ms < normalLoMs || ms > normalHiMs {
			t.Fatalf("healthy work %d ms", ms)
		}
		if ms := workMs(1, id, 0, 1000, false); ms < slowLoMs || ms > slowHiMs {
			t.Fatalf("stalled work %d ms", ms)
		}
	}
	if slow < 140 || slow > 260 {
		t.Fatalf("%d of 2000 stalled with a 100 per thousand share", slow)
	}
	if workMs(1, 5, 0, 500, false) != workMs(1, 5, 0, 500, false) {
		t.Fatal("work time is not repeatable")
	}
	differs := false
	for id := int64(0); id < 50; id++ {
		differs = differs || workMs(1, id, 0, 500, false) != workMs(1, id, 1, 500, false)
	}
	if !differs {
		t.Fatal("the second copy never differs from the first")
	}
}

func TestSimulatedWorldStalledLookupHoldsThePageOnlyWithoutHedging(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		cfg := Config{Seed: seed, K: exampleK, Requests: 1, Stalled: []int64{2}}
		without, _ := Scenario(cfg)
		cfg.Hedge = true
		with, _ := Scenario(cfg)
		if len(without.LatenciesMs) != 1 || without.LatenciesMs[0] < slowLoMs {
			t.Fatalf("seed %d: without %+v", seed, *without)
		}
		if len(with.LatenciesMs) != 1 || with.LatenciesMs[0] > UsualP95Ms()+2*netHiMs+normalHiMs || with.Calls <= without.Calls {
			t.Fatalf("seed %d: with %+v", seed, *with)
		}
	}
}
