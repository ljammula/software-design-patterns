package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type fakeDisk struct {
	pages map[int64][]byte
	reads []int64
	// lose hides a page from reads once it has been written, to model a store that drops a write
	lose func(page int64) bool
}

func newFakeDisk() *fakeDisk { return &fakeDisk{pages: map[int64][]byte{}} }

func (d *fakeDisk) Write(page int64, data []byte) error {
	d.pages[page] = append([]byte(nil), data...)
	return nil
}

func (d *fakeDisk) Read(page int64) ([]byte, bool, error) {
	d.reads = append(d.reads, page)
	if d.lose != nil && d.lose(page) {
		return nil, false, nil
	}
	data, ok := d.pages[page]
	return data, ok, nil
}

func (d *fakeDisk) Sync() error { return nil }

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

type event struct {
	at  int64
	seq int
	run func()
}

// fakeWorld is a network and a clock in one: every message takes 5 ms, and events run in time order.
type fakeWorld struct {
	now    int64
	seq    int
	events []event
	nodes  map[string]sim.Handler
	sent   []string // "from>to" of each message, in order
}

func newFakeWorld() *fakeWorld { return &fakeWorld{nodes: map[string]sim.Handler{}} }

func (f *fakeWorld) AddNode(name string, h sim.Handler) { f.nodes[name] = h }
func (f *fakeWorld) Now() int64                         { return f.now }

func (f *fakeWorld) push(at int64, run func()) {
	f.seq++
	f.events = append(f.events, event{at, f.seq, run})
}

func (f *fakeWorld) After(_ string, ms int64, fn func()) { f.push(f.now+ms, fn) }

func (f *fakeWorld) Send(from, to string, msg any) {
	f.sent = append(f.sent, from+">"+to)
	f.push(f.now+5, func() { f.nodes[to].Receive(from, msg) })
}

func (f *fakeWorld) pump() {
	for len(f.events) > 0 {
		best := 0
		for i, e := range f.events {
			if e.at < f.events[best].at || (e.at == f.events[best].at && e.seq < f.events[best].seq) {
				best = i
			}
		}
		e := f.events[best]
		f.events = slices.Delete(f.events, best, best+1)
		f.now = e.at
		e.run()
	}
}

// chain is 0 <- 1 <- 2 <- 3 <- 4: node i references node i-1.
func chain() Graph {
	return Graph{Refs: [][]int{{}, {0}, {1}, {2}, {3}}}
}

// diamond has node 3 reach 1 and 2, which both reach 0.
func diamond() Graph {
	return Graph{Refs: [][]int{{}, {0}, {0}, {1, 2}}}
}

func runFake(t *testing.T, cfg Config) (*Outcome, *fakeWorld, *fakeDisk, *fakeMarker) {
	t.Helper()
	w, d, m := newFakeWorld(), newFakeDisk(), &fakeMarker{}
	out, err := Run(w, w, m, d, cfg)
	if err != nil {
		t.Fatal(err)
	}
	w.pump()
	return out, w, d, m
}

func TestReachFollowsReferencesToTheDepthAndCountsEachNodeOnce(t *testing.T) {
	if got := Reach(chain(), 4, 2); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("chain from 4, depth 2: %v", got)
	}
	if got := Reach(diamond(), 3, 1); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("diamond from 3, depth 1: %v", got)
	}
	if got := Reach(diamond(), 3, 2); !slices.Equal(got, []int{0, 1, 2}) {
		t.Errorf("diamond from 3, depth 2: %v", got)
	}
	if got := Reach(diamond(), 3, 9); !slices.Equal(got, []int{0, 1, 2}) {
		t.Errorf("a depth past the end of the graph: %v", got)
	}
}

func TestRecordRoundTripAndShortRecords(t *testing.T) {
	refs, err := decodeRecord(encodeRecord([]int{7, 3, 99}))
	if err != nil || !slices.Equal(refs, []int{7, 3, 99}) {
		t.Fatalf("%v %v", refs, err)
	}
	for _, bad := range [][]byte{nil, {0, 0}, {0, 0, 0, 2, 0, 0, 0, 1}} {
		if _, err := decodeRecord(bad); err == nil {
			t.Errorf("record %v decoded", bad)
		}
	}
}

func TestBothArmsReturnTheTrueSet(t *testing.T) {
	for _, tc := range []struct {
		g            Graph
		start, depth int
	}{{chain(), 4, 1}, {chain(), 4, 3}, {diamond(), 3, 1}, {diamond(), 3, 2}, {diamond(), 3, 5}} {
		for _, traversal := range []bool{false, true} {
			out, _, _, _ := runFake(t, Config{Traversal: traversal, Graph: tc.g, Start: tc.start, Depth: tc.depth})
			want := Reach(tc.g, tc.start, tc.depth)
			if !out.Done || out.Wrong != 0 || !slices.Equal(out.Result, want) {
				t.Errorf("traversal=%v start %d depth %d: %+v, want %v", traversal, tc.start, tc.depth, out, want)
			}
		}
	}
}

func TestWithoutTheQueryEachNodeBeforeTheLastStepCostsARoundTrip(t *testing.T) {
	out, w, _, _ := runFake(t, Config{Graph: chain(), Start: 4, Depth: 3})
	// nodes 4, 3 and 2 are looked up; node 1 is named by node 2's list and its own list is not wanted
	if out.RoundTrips != 3 || len(w.sent) != 6 {
		t.Fatalf("round trips %d, messages %v", out.RoundTrips, w.sent)
	}
}

func TestAMessageForEveryReplyIsSentOneAfterAnother(t *testing.T) {
	_, w, _, _ := runFake(t, Config{Graph: chain(), Start: 4, Depth: 3})
	want := []string{"client>server", "server>client", "client>server", "server>client", "client>server", "server>client"}
	if !slices.Equal(w.sent, want) {
		t.Fatalf("messages %v: a lookup must wait for the reply before the next is sent", w.sent)
	}
}

func TestWithTheQueryOneRequestAndOneReply(t *testing.T) {
	out, w, _, _ := runFake(t, Config{Traversal: true, Graph: chain(), Start: 4, Depth: 3})
	if out.RoundTrips != 1 || !slices.Equal(w.sent, []string{"client>server", "server>client"}) {
		t.Fatalf("round trips %d, messages %v", out.RoundTrips, w.sent)
	}
}

func TestTheServerReadsTheSameListsEitherWay(t *testing.T) {
	g := Draw(sim.NewWorld(3, sim.Options{}).Stream("workload"), 60, 3)
	var reads [2][]int64
	for i, traversal := range []bool{false, true} {
		out, _, d, _ := runFake(t, Config{Traversal: traversal, Graph: g, Start: 59, Depth: 3})
		if out.ServerReads != len(d.reads) {
			t.Errorf("traversal=%v: counted %d reads, disk saw %d", traversal, out.ServerReads, len(d.reads))
		}
		reads[i] = slices.Clone(d.reads)
		slices.Sort(reads[i])
	}
	if !slices.Equal(reads[0], reads[1]) {
		t.Fatalf("lists read differ:\n%v\n%v", reads[0], reads[1])
	}
}

func TestTheLongestRequestIsOneReadForALookupAndEveryReadForAQuery(t *testing.T) {
	cfg := Config{Graph: diamond(), Start: 3, Depth: 3}
	lookups, _, _, _ := runFake(t, cfg)
	cfg.Traversal = true
	query, _, _, _ := runFake(t, cfg)
	if lookups.LongestMs != readMs || query.LongestMs != int64(query.ServerReads)*readMs || query.ServerReads < 3 {
		t.Fatalf("lookups %+v, query %+v", lookups, query)
	}
}

func TestTheQueryAnswersSoonerWhenTheQuestionIsDeep(t *testing.T) {
	cfg := Config{Graph: chain(), Start: 4, Depth: 4}
	lookups, _, _, _ := runFake(t, cfg)
	cfg.Traversal = true
	query, _, _, _ := runFake(t, cfg)
	if query.DoneAt >= lookups.DoneAt {
		t.Fatalf("query done at %d ms, lookups at %d ms", query.DoneAt, lookups.DoneAt)
	}
}

func TestARequestThatArrivesWhileTheServerIsBusyWaits(t *testing.T) {
	w, d := newFakeWorld(), newFakeDisk()
	out := &Outcome{}
	if err := Load(d, diamond()); err != nil {
		t.Fatal(err)
	}
	s := &server{net: w, clock: w, disk: d, mark: &fakeMarker{}, out: out}
	w.AddNode(serverName, s)
	probe := &recorder{w: w}
	w.AddNode("probe", probe)
	w.After("probe", 0, func() {
		w.Send("probe", serverName, walkReq{Start: 3, Depth: 3})
		w.Send("probe", serverName, lookupReq{Node: 0})
	})
	w.pump()
	if len(probe.at) != 2 || probe.at[1] != probe.at[0]+readMs {
		t.Fatalf("replies at %v: the second must leave %d ms after the first", probe.at, readMs)
	}
}

type recorder struct {
	w  *fakeWorld
	at []int64
}

func (r *recorder) Receive(string, any) { r.at = append(r.at, r.w.Now()) }

func TestAnUnreadableListIsReported(t *testing.T) {
	w, d, m := newFakeWorld(), newFakeDisk(), &fakeMarker{}
	d.lose = func(page int64) bool { return page == 2 }
	out, err := Run(w, w, m, d, Config{Graph: chain(), Start: 4, Depth: 4})
	if err != nil {
		t.Fatal(err)
	}
	w.pump()
	if out.Err == nil {
		t.Fatal("a list that came back empty was not reported")
	}
}

func TestAQuestionOutsideTheGraphIsRefused(t *testing.T) {
	for _, cfg := range []Config{
		{Graph: chain(), Start: 9, Depth: 1},
		{Graph: chain(), Start: -1, Depth: 1},
		{Graph: chain(), Start: 4, Depth: 0},
	} {
		w := newFakeWorld()
		if _, err := Run(w, w, &fakeMarker{}, newFakeDisk(), cfg); err == nil {
			t.Errorf("%+v was accepted", cfg)
		}
	}
}

func TestMarksNameTheStages(t *testing.T) {
	_, _, _, m := runFake(t, Config{Graph: chain(), Start: 4, Depth: 2})
	if want := []string{"client:hop_lookup", "client:answer_ready"}; !slices.Equal(m.tags, want) {
		t.Errorf("lookups: %v", m.tags)
	}
	_, _, _, m = runFake(t, Config{Traversal: true, Graph: chain(), Start: 4, Depth: 2})
	if want := []string{"client:query_sent", "server:server_walk", "client:answer_ready"}; !slices.Equal(m.tags, want) {
		t.Errorf("query: %v", m.tags)
	}
}

func TestDrawReferencesDistinctLowerNodes(t *testing.T) {
	for seed := uint64(1); seed <= 30; seed++ {
		g := Draw(sim.NewWorld(seed, sim.Options{}).Stream("workload"), 50, 4)
		for i, refs := range g.Refs {
			if len(refs) != min(4, i) || !slices.IsSorted(refs) || len(slices.Compact(slices.Clone(refs))) != len(refs) {
				t.Fatalf("seed %d node %d: %v", seed, i, refs)
			}
			for _, r := range refs {
				if r < 0 || r >= i {
					t.Fatalf("seed %d node %d references %d", seed, i, r)
				}
			}
		}
	}
}

func TestSimulatedWorldQueryTakesOneRoundTripAndAnswersSooner(t *testing.T) {
	run := func(traversal bool) *Outcome {
		w := sim.NewWorld(exampleSeed, sim.Options{})
		g := Draw(w.Stream("workload"), exampleNodes, exampleFan)
		out, err := Run(w, w, w.Log, w.Disk("server"), Config{Traversal: traversal, Graph: g, Start: exampleNodes - 1, Depth: exampleDepth})
		if err != nil {
			t.Fatal(err)
		}
		w.Run(1 << 30)
		if !out.Done || out.Wrong != 0 {
			t.Fatalf("traversal=%v: %+v", traversal, out)
		}
		return out
	}
	lookups, query := run(false), run(true)
	if query.RoundTrips != 1 || lookups.RoundTrips < 10 {
		t.Errorf("round trips: lookups %d, query %d", lookups.RoundTrips, query.RoundTrips)
	}
	if query.DoneAt*3 >= lookups.DoneAt {
		t.Errorf("time: lookups %d ms, query %d ms", lookups.DoneAt, query.DoneAt)
	}
	if query.ServerReads != lookups.ServerReads || query.LongestMs <= lookups.LongestMs {
		t.Errorf("server: lookups %+v, query %+v", lookups, query)
	}
}
