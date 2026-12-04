package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously and records every read the clients send.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	reads    []readReq
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	if r, ok := msg.(readReq); ok {
		n.reads = append(n.reads, r)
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

type fakeRecorder struct{ tags, results []string }

func (r *fakeRecorder) Mark(node, tag string)          { r.tags = append(r.tags, node+":"+tag) }
func (r *fakeRecorder) Result(node, name, data string) { r.results = append(r.results, name+" "+data) }

// small is 6 collections on 2 machines with one added at 0 ms. Collections 5 and 6 (indexes 4, 5) move to
// machine 3, one from each donor, and arrive 60 ms later.
func small(shared bool, reads ...Read) Config {
	return Config{Shared: shared, Initial: 2, Added: 1, Collections: 6, ScaleAtMs: 0, Reads: reads}
}

func setup(cfg Config) (*Outcome, *fakeNet, *fakeClock, *fakeRecorder) {
	n, c, r := &fakeNet{}, &fakeClock{}, &fakeRecorder{}
	return Run(n, c, r, cfg), n, c, r
}

func TestPlanGivesEveryAddedMachineItsEvenShare(t *testing.T) {
	for _, added := range []int{1, 2, 4, 12} {
		moves := planMoves(48, 4, added)
		held := make([]int, 4+added+1)
		for c, m := range initialOwners(48, 4) {
			held[m]++
			_ = c
		}
		seen := map[int]bool{}
		for _, m := range moves {
			held[m.From]--
			held[m.To]++
			if m.From > 4 || m.To <= 4 || seen[m.Collection] {
				t.Fatalf("added %d: bad move %+v", added, m)
			}
			seen[m.Collection] = true
		}
		for m := 1; m <= 4+added; m++ {
			if want := 48 / (4 + added); held[m] != want && held[m] != want+1 {
				t.Errorf("added %d: machine %d holds %d", added, m, held[m])
			}
		}
	}
}

func TestPlanNumbersEachDonorsCopiesInOrder(t *testing.T) {
	next := map[int]int{}
	for _, m := range planMoves(48, 4, 4) {
		next[m.From]++
		if m.Order != next[m.From] {
			t.Fatalf("donor %d: copy %+v out of order", m.From, m)
		}
	}
	if len(next) != 4 {
		t.Fatalf("donors: %v", next)
	}
}

func TestOwnDiskReadGoesToTheOldOwnerUntilTheCopyArrives(t *testing.T) {
	out, n, c, r := setup(small(false, Read{At: 10, Collection: 5}, Read{At: 100, Collection: 5}))
	c.runUntil(500)
	if len(n.reads) != 2 || n.reads[0].Machine != 2 || n.reads[1].Machine != 3 {
		t.Fatalf("reads went to %+v", n.reads)
	}
	if out.BytesMovedMB != 2*collectionMB || out.ReadyMs != bootMs+copyMs || len(r.results) != 2 {
		t.Fatalf("%+v results %v", *out, r.results)
	}
	if !slices.Contains(r.tags, "analysers:ready") || !slices.Contains(r.tags, "ops:scale_out") || !slices.Contains(r.tags, "clients:reads_done") {
		t.Fatalf("marks %v", r.tags)
	}
}

func TestSharedStorageMovesNothingAndTheAddedMachineJoinsAfterItStarts(t *testing.T) {
	cfg := small(true, Read{At: 1}, Read{At: 2}, Read{At: 3}, Read{At: 4}, Read{At: 20}, Read{At: 21}, Read{At: 22})
	out, n, c, _ := setup(cfg)
	c.runUntil(500)
	var machines []int
	for _, r := range n.reads {
		machines = append(machines, r.Machine)
	}
	// Before the new machine has started (10 ms) reads alternate over the 2 running machines; after, over all 3.
	if !slices.Equal(machines, []int{1, 2, 1, 2, 2, 3, 1}) {
		t.Fatalf("machines %v", machines)
	}
	if out.BytesMovedMB != 0 || out.ReadyMs != bootMs || out.Answered != 7 {
		t.Fatalf("%+v", *out)
	}
}

func TestReadTimesFollowWhereTheDataLives(t *testing.T) {
	own, _, c1, _ := setup(small(false, Read{At: 0, Collection: 0}, Read{At: 1, Collection: 0, Scan: true}))
	c1.runUntil(500)
	if own.TotalReadMs != cpuMs+(cpuMs+diskScanMs) {
		t.Fatalf("own disk total %d", own.TotalReadMs)
	}
	shared, _, c2, _ := setup(small(true, Read{At: 0, Collection: 0}, Read{At: 1, Collection: 0, Scan: true}))
	c2.runUntil(500)
	if shared.TotalReadMs != (cpuMs+storeFetchMs)+(cpuMs+storeScanMs) {
		t.Fatalf("shared total %d", shared.TotalReadMs)
	}
}

func TestDrawReadsAreTheSameForTheSameSeed(t *testing.T) {
	a, b := drawReads(3, 50, 20, 2, 300, 48), drawReads(3, 50, 20, 2, 300, 48)
	scans := 0
	for i := range a {
		if a[i] != b[i] || a[i].At != 20+int64(i+1)*2 || a[i].Collection < 0 || a[i].Collection >= 48 {
			t.Fatalf("read %d: %+v %+v", i, a[i], b[i])
		}
		if a[i].Scan {
			scans++
		}
	}
	if scans == 0 || scans == len(a) {
		t.Fatalf("scans %d of %d at 300 per thousand", scans, len(a))
	}
}

func TestSimulatedClusterMovesDataOnlyWithOwnDisks(t *testing.T) {
	own, _ := Scenario(exampleSeed, exampleConfig(false), exampleRunMs, 0)
	shared, _ := Scenario(exampleSeed, exampleConfig(true), exampleRunMs, 0)
	if own.BytesMovedMB != 16*collectionMB || shared.BytesMovedMB != 0 {
		t.Fatalf("bytes moved: %d against %d", own.BytesMovedMB, shared.BytesMovedMB)
	}
	if shared.ReadyMs >= own.ReadyMs || shared.TotalReadMs <= own.TotalReadMs {
		t.Fatalf("own %+v shared %+v", *own, *shared)
	}
	if own.Answered != exampleReads || shared.Answered != exampleReads {
		t.Fatalf("answered %d and %d", own.Answered, shared.Answered)
	}
}

func TestExampleIsTheSameOnEveryRun(t *testing.T) {
	p := pattern{}
	first := p.Example()
	for i := 0; i < 3; i++ {
		if p.Example() != first {
			t.Fatalf("run %d differs", i)
		}
	}
}
