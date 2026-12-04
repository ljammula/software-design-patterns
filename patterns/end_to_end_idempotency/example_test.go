package main

import (
	"errors"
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

func (n *fakeNet) handler(name string) sim.Handler { return n.handlers[slices.Index(n.names, name)] }

type timer struct {
	at int64
	fn func()
}

type fakeClock struct {
	now    int64
	timers []timer
}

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

// fakeStore keeps durable pages and a buffer of unsynced writes, and records each call, in order. Reads see the
// buffer, as the simulated disk does.
type fakeStore struct {
	pages     map[int64][]byte
	pending   map[int64][]byte
	calls     []string
	failing   bool  // every Write fails
	syncFails int   // the next this-many Syncs fail
	readErr   error // every Read fails
}

func (s *fakeStore) Write(page int64, data []byte) error {
	s.calls = append(s.calls, "write")
	if s.failing {
		return errors.New("disk down")
	}
	if s.pending == nil {
		s.pending = map[int64][]byte{}
	}
	s.pending[page] = slices.Clone(data)
	return nil
}

func (s *fakeStore) Read(page int64) ([]byte, bool, error) {
	s.calls = append(s.calls, "read")
	if s.readErr != nil {
		return nil, false, s.readErr
	}
	if data, ok := s.pending[page]; ok {
		return data, true, nil
	}
	data, ok := s.pages[page]
	return data, ok, nil
}

func (s *fakeStore) Sync() error {
	s.calls = append(s.calls, "sync")
	if s.syncFails > 0 {
		s.syncFails--
		return errors.New("sync failed")
	}
	if s.pages == nil {
		s.pages = map[int64][]byte{}
	}
	for _, k := range sim.SortedKeys(s.pending) {
		s.pages[k] = s.pending[k]
	}
	s.pending = nil
	return nil
}

// pageOf is the durable page, read back.
func pageOf(s *fakeStore) page {
	p, _ := decode(s.pages[pageNo], true)
	return p
}

type rig struct {
	out   *Outcome
	net   *fakeNet
	clock *fakeClock
	mark  *fakeMarker
	store *fakeStore
}

func setup(cfg Config, silent ...string) rig {
	r := rig{net: &fakeNet{silent: silent}, clock: &fakeClock{}, mark: &fakeMarker{}, store: &fakeStore{}}
	r.out = Run(r.net, r.clock, r.mark, r.store, cfg)
	return r
}

// request sends a request to the logbook as the app, bypassing the app's own timers.
func (r rig) request(id, km int64) {
	r.net.handler(logbookNode).Receive(phoneNode, addReq{ID: id, Km: km})
}

func (r rig) replies() []addResp {
	var out []addResp
	for _, s := range r.net.sends {
		if m, ok := s.msg.(addResp); ok {
			out = append(out, m)
		}
	}
	return out
}

func TestWithoutAnIdEveryRequestIsAdded(t *testing.T) {
	r := setup(Config{}, phoneNode)
	r.request(1, 4)
	r.request(1, 4)
	r.clock.runUntil(100)
	if got := pageOf(r.store); got.Total != 8 || r.out.Applied != 2 || len(got.Seen) != 0 {
		t.Fatalf("page %+v, applied %d", got, r.out.Applied)
	}
}

func TestAStoredIdMakesARepeatAnswerFromTheStoredReply(t *testing.T) {
	r := setup(Config{Dedup: true}, phoneNode)
	r.request(1, 4)
	r.clock.runUntil(100)
	r.request(1, 4)
	r.clock.runUntil(200)
	got := pageOf(r.store)
	if got.Total != 4 || r.out.Applied != 1 || r.out.Repeats != 1 {
		t.Fatalf("page %+v, applied %d, repeats %d", got, r.out.Applied, r.out.Repeats)
	}
	if rs := r.replies(); len(rs) != 2 || rs[0] != rs[1] || rs[0].Total != 4 {
		t.Fatalf("replies %+v", rs)
	}
}

func TestTheIdAndTheTotalGoInOneWriteAndARepeatWritesNothing(t *testing.T) {
	r := setup(Config{Dedup: true}, phoneNode)
	r.request(1, 4)
	r.request(2, 3)
	if !slices.Equal(r.store.calls, []string{"write", "sync", "write", "sync"}) {
		t.Fatalf("store calls %v", r.store.calls)
	}
	got := pageOf(r.store)
	if got.Total != 7 || !slices.Equal(got.Seen, []reply{{1, 4}, {2, 7}}) {
		t.Fatalf("page %+v", got)
	}
	r.store.calls = nil
	r.request(2, 3)
	if len(r.store.calls) != 0 {
		t.Fatalf("a repeat touched the disk: %v", r.store.calls)
	}
}

func TestRestartReloadsTheTotalAndTheIds(t *testing.T) {
	r := setup(Config{Dedup: true}, phoneNode)
	r.request(1, 4)
	l := r.net.handler(logbookNode).(*logbook)
	l.st = page{} // the crash loses memory
	l.Restart()
	r.request(1, 4)
	if got := pageOf(r.store); got.Total != 4 || r.out.Repeats != 1 || l.st.Total != 4 {
		t.Fatalf("page %+v, repeats %d, memory %+v", got, r.out.Repeats, l.st)
	}
}

func TestADiskFailureMeansAnErrorReply(t *testing.T) {
	r := setup(Config{Dedup: true}, phoneNode)
	r.store.failing = true
	r.request(1, 4)
	r.clock.runUntil(100)
	if rs := r.replies(); r.out.Applied != 0 || len(rs) != 1 || !rs[0].Failed {
		t.Fatalf("applied %d, replies %+v after a failed write", r.out.Applied, rs)
	}
}

func TestTheAppResendsUntilAnsweredThenStops(t *testing.T) {
	r := setup(Config{Intents: []int64{4}}, logbookNode)
	r.clock.runUntil(10 * attemptMs)
	if r.out.Resends != maxAttempts-1 || r.out.Acked != 0 {
		t.Fatalf("resends %d, acked %d with a silent logbook", r.out.Resends, r.out.Acked)
	}
	r2 := setup(Config{Intents: []int64{4}})
	r2.clock.runUntil(10 * attemptMs)
	if r2.out.Resends != 0 || r2.out.Acked != 1 {
		t.Fatalf("resends %d, acked %d with an answering logbook", r2.out.Resends, r2.out.Acked)
	}
}

func TestSimulatedWorldTheExampleDoublesWithoutAnIdAndNotWith(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		without, _ := Scenario(seed, exampleConfig(false), exampleFaults())
		with, _ := Scenario(seed, exampleConfig(true), exampleFaults())
		if without.Final != 14 || without.Applied != 4 {
			t.Fatalf("seed %d: without total %d, applied %d", seed, without.Final, without.Applied)
		}
		if with.Final != 7 || with.Applied != 2 || with.Repeats != 2 || with.Stored != 2 || with.Acked != 2 {
			t.Fatalf("seed %d: with %+v", seed, *with)
		}
	}
}

func TestAFailedSyncLeavesTheStateAloneAndTheRetryIsAppliedOnce(t *testing.T) {
	for _, dedup := range []bool{false, true} {
		r := setup(Config{Intents: []int64{4}, Dedup: dedup})
		r.store.syncFails = 1
		r.clock.runUntil(2000)
		got := pageOf(r.store)
		if got.Total != 4 || r.out.Intended != 4 || r.out.Applied != 1 || r.out.Acked != 1 || r.out.Resends != 1 {
			t.Fatalf("dedup %v: page %+v, %+v", dedup, got, *r.out)
		}
		failed := 0
		for _, s := range r.replies() {
			if s.Failed {
				failed++
			}
		}
		if failed != 1 {
			t.Fatalf("dedup %v: %d error replies", dedup, failed)
		}
	}
}

func TestAFailedWriteDoesNotChangeMemory(t *testing.T) {
	r := setup(Config{Dedup: true}, phoneNode)
	l := r.net.handler(logbookNode).(*logbook)
	r.store.failing = true
	r.request(1, 4)
	if l.st.Total != 0 || len(l.st.Seen) != 0 || r.out.Applied != 0 {
		t.Fatalf("memory changed after a failed write: %+v", l.st)
	}
	r.store.failing = false
	r.request(1, 4)
	if l.st.Total != 4 || len(l.st.Seen) != 1 || r.out.Applied != 1 {
		t.Fatalf("retry after recovery: %+v", l.st)
	}
}

func TestLogbookRefusesUntilItReadsAValidPage(t *testing.T) {
	r := setup(Config{Dedup: true}, phoneNode)
	l := r.net.handler(logbookNode).(*logbook)
	r.store.pages = map[int64][]byte{pageNo: []byte("{not json")}
	l.Restart()
	r.request(1, 4)
	if l.ready || r.out.Applied != 0 || len(r.replies()) != 1 || !r.replies()[0].Failed {
		t.Fatalf("served on an unreadable page: ready %v, %+v", l.ready, r.replies())
	}
	r.store.readErr = errors.New("read failed")
	l.Restart()
	r.request(1, 4)
	if l.ready || r.out.Applied != 0 {
		t.Fatal("served after a read error")
	}
	r.store.readErr = nil
	r.store.pages = map[int64][]byte{pageNo: []byte(`{"total":9,"seen":[{"id":7,"total":9}]}`)}
	r.request(1, 4) // no restart: the next request tries the read again
	if !l.ready || l.st.Total != 13 || r.out.Applied != 1 {
		t.Fatalf("did not recover: ready %v, %+v", l.ready, l.st)
	}
}

func TestAMarshalErrorMeansNoAnswerAndNoChange(t *testing.T) {
	r := setup(Config{Dedup: true}, phoneNode)
	l := r.net.handler(logbookNode).(*logbook)
	l.marshal = func(any) ([]byte, error) { return nil, errors.New("cannot encode") }
	r.request(1, 4)
	if l.st.Total != 0 || r.out.Applied != 0 || len(r.store.calls) != 0 || !r.replies()[0].Failed {
		t.Fatalf("%+v %v %+v", l.st, r.store.calls, r.replies())
	}
}
