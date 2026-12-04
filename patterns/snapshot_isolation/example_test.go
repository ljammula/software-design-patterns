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

// fakeNet delivers synchronously and records every send.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	sends    []sent
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, sent{from, to, msg})
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

type timer struct {
	at int64
	fn func()
}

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

// reader records the answers a store sends to it.
type reader struct{ got []readResp }

func (r *reader) Receive(_ string, msg any) {
	if m, ok := msg.(readResp); ok {
		r.got = append(r.got, m)
	}
}

// storeOnly is a database wired to a reader, so a test sends it reads and moves by hand.
func storeOnly(cfg Config) (*store, *reader, *Outcome) {
	n, m := &fakeNet{}, &fakeMarker{}
	out := &Outcome{Pairs: []Pair{{60, 40}}}
	s := newStore(n, m, cfg, out)
	r := &reader{}
	n.AddNode(dbNode, s)
	n.AddNode(auditorNode, r)
	return s, r, out
}

func read(s *store, count int64, shop string, snap int64) {
	s.Receive(auditorNode, readReq{Count: count, Shop: shop, Snap: snap})
}

func move(s *store, from, to string, tins int64) {
	s.Receive(moverNode, moveReq{From: from, To: to, N: tins})
}

func TestWithoutSnapshotsEveryReadSeesTheLatestCommit(t *testing.T) {
	s, r, _ := storeOnly(Config{})
	read(s, 1, northShop, 0)
	move(s, northShop, southShop, 20)
	read(s, 1, southShop, 0)
	if r.got[0].Stock != 60 || r.got[1].Stock != 60 {
		t.Fatalf("reads %+v, want north 60 before the move and south 60 after it", r.got)
	}
}

func TestSnapshotReadIgnoresCommitsAfterTheCountBegan(t *testing.T) {
	s, r, _ := storeOnly(Config{Snapshots: true})
	read(s, 1, northShop, 0)
	move(s, northShop, southShop, 20)
	read(s, 1, southShop, r.got[0].Snap)
	if r.got[1].Stock != 40 || r.got[0].Snap != r.got[1].Snap {
		t.Fatalf("reads %+v, want south 40 from the count's own snapshot", r.got)
	}
	read(s, 2, southShop, 0)
	if r.got[2].Stock != 60 {
		t.Fatalf("a count that began after the move read south %d, want 60", r.got[2].Stock)
	}
}

func TestSnapshotsCountEachCommitAndKeepOldVersionsWhileAPinNeedsThem(t *testing.T) {
	s, r, out := storeOnly(Config{Snapshots: true})
	read(s, 1, northShop, 0)
	move(s, northShop, southShop, 20)
	if out.PeakVersions != 4 || out.Collected != 0 || s.held() != 4 {
		t.Fatalf("peak %d, collected %d, held %d while a count is pinned", out.PeakVersions, out.Collected, s.held())
	}
	s.Receive(auditorNode, countDone{Count: 1})
	if out.Collected != 2 || s.held() != 2 {
		t.Fatalf("collected %d, held %d after the count ended", out.Collected, s.held())
	}
	if len(r.got) != 1 {
		t.Fatalf("answers %d", len(r.got))
	}
}

func TestOldestPinSetsWhatIsKept(t *testing.T) {
	s, _, out := storeOnly(Config{Snapshots: true})
	read(s, 1, northShop, 0) // pinned at the initial commit
	move(s, northShop, southShop, 10)
	read(s, 2, northShop, 0) // pinned after the first move
	move(s, southShop, northShop, 10)
	s.Receive(auditorNode, countDone{Count: 1})
	// count 2 still reads from the commit after the first move: its version and the newer one stay
	if s.held() != 4 {
		t.Fatalf("held %d with the second count pinned, want 4", s.held())
	}
	s.Receive(auditorNode, countDone{Count: 2})
	if s.held() != 2 || out.Collected != 4 {
		t.Fatalf("held %d, collected %d after both counts ended", s.held(), out.Collected)
	}
}

func TestWithoutSnapshotsTheDatabaseKeepsOneVersionPerShop(t *testing.T) {
	s, _, out := storeOnly(Config{})
	move(s, northShop, southShop, 10)
	move(s, southShop, northShop, 5)
	if s.held() != 2 || out.PeakVersions != 2 || out.Collected != 0 {
		t.Fatalf("held %d, peak %d, collected %d", s.held(), out.PeakVersions, out.Collected)
	}
}

func TestAMoveIsOneCommitThatChangesBothShops(t *testing.T) {
	s, _, out := storeOnly(Config{Snapshots: true})
	move(s, northShop, southShop, 20)
	if s.stockAt(northShop, 0) != 40 || s.stockAt(southShop, 0) != 60 || !slices.Equal(out.Pairs, []Pair{{60, 40}, {40, 60}}) {
		t.Fatalf("north %d south %d pairs %v", s.stockAt(northShop, 0), s.stockAt(southShop, 0), out.Pairs)
	}
}

func TestAuditorReadsNorthThenSouthAndTotals(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, Config{Snapshots: true}, Plan{CountAt: []int64{5}})
	c.runUntil(5)
	got := out.Counts[0]
	if !got.Done || got.North != 60 || got.South != 40 || got.Total() != 100 {
		t.Fatalf("%+v", got)
	}
	var order []string
	for _, s := range n.sends {
		if r, ok := s.msg.(readReq); ok {
			order = append(order, r.Shop)
		}
	}
	if !slices.Equal(order, []string{northShop, southShop}) {
		t.Fatalf("read order %v", order)
	}
	if !slices.Equal(m.tags, []string{"auditor:first_read", "auditor:second_read", "auditor:counted"}) {
		t.Fatalf("marks %v", m.tags)
	}
}

func TestAuditorOnlyTellsTheDatabaseItIsDoneWhenSnapshotsAreOn(t *testing.T) {
	for _, snaps := range []bool{false, true} {
		n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
		Run(n, c, m, Config{Snapshots: snaps}, Plan{CountAt: []int64{5}})
		c.runUntil(5)
		done := 0
		for _, s := range n.sends {
			if _, ok := s.msg.(countDone); ok {
				done++
			}
		}
		if (done == 1) != snaps || done > 1 {
			t.Fatalf("snapshots %v: %d done messages", snaps, done)
		}
	}
}

func TestSimulatedWorldTearsACountWithoutSnapshotsAndNotWith(t *testing.T) {
	without, _ := Scenario(exampleSeed, Config{})
	c := without.Counts[0]
	if !c.Done || c.North != 60 || c.South != 60 || slices.Contains(without.Pairs, c.Pair()) {
		t.Fatalf("without snapshots: %+v pairs %v", c, without.Pairs)
	}
	with, _ := Scenario(exampleSeed, Config{Snapshots: true})
	c = with.Counts[0]
	if !c.Done || c.North != 60 || c.South != 40 || !slices.Contains(with.Pairs, c.Pair()) {
		t.Fatalf("with snapshots: %+v pairs %v", c, with.Pairs)
	}
	if with.PeakVersions != 4 || with.Collected != 2 {
		t.Fatalf("versions: peak %d, collected %d", with.PeakVersions, with.Collected)
	}
}

func TestPeakCountsVersionsBeforeTheyAreCleared(t *testing.T) {
	s, _, out := storeOnly(Config{Snapshots: true})
	if out.PeakVersions != 2 {
		t.Fatalf("initial peak %d, want the two starting versions", out.PeakVersions)
	}
	move(s, northShop, southShop, 10) // no count is pinned, so the old versions go at once
	if s.held() != 2 || out.PeakVersions != 4 {
		t.Fatalf("held %d, peak %d: the peak should show the four versions that existed before clearing", s.held(), out.PeakVersions)
	}
}

func TestAlternatingMovesTearACountWithoutSnapshotsAndNotWith(t *testing.T) {
	// North is read, then 20 tins move north to south and 10 move back, then south is read.
	plan := Plan{CountAt: []int64{10}, Moves: []Move{
		{At: 15, From: northShop, To: southShop, N: 20},
		{At: 17, From: southShop, To: northShop, N: 10},
	}}
	run := func(cfg Config) *Outcome {
		w := sim.NewWorld(exampleSeed, sim.Options{Faults: scenarioFaults()})
		out := Run(w, w, w.Log, cfg, plan)
		w.Run(runUntilMs)
		return out
	}
	if without := run(Config{}); Correct(*without) {
		t.Fatalf("a count of %+v matched a pair that existed: %v", without.Counts[0], without.Pairs)
	}
	if with := run(Config{Snapshots: true}); !Correct(*with) {
		t.Fatalf("snapshot count %+v is not in %v", with.Counts[0], with.Pairs)
	}
}
