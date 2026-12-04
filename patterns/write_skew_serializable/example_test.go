package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously and keeps every message it carried.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	sent     []any
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sent = append(n.sent, msg)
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

func farms(specs ...Farm) []Farm { return specs }

func run(cfg Config, fs []Farm) (*Outcome, *fakeMarker) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := Run(n, c, m, cfg, fs)
	c.runUntil(1000)
	return out, m
}

func TestAFarmThatFitsRaisesItsAllotment(t *testing.T) {
	out, _ := run(Config{Track: true}, farms(Farm{Name: "a", Allotted: 40, Want: 15, ThinkMs: 5}))
	if !out.Results[0].Granted || !slices.Equal(out.Totals, []int64{40, 55}) {
		t.Fatalf("%+v totals %v", out.Results, out.Totals)
	}
}

func TestAFarmThatDoesNotFitDeclinesWithoutAWrite(t *testing.T) {
	out, _ := run(Config{}, farms(Farm{Name: "a", Allotted: 90, Want: 15, ThinkMs: 5}))
	if !out.Results[0].Declined || out.Results[0].Granted || !slices.Equal(out.Totals, []int64{90}) {
		t.Fatalf("%+v totals %v", out.Results, out.Totals)
	}
}

// overlapping starts two farms before either commit: both read the same snapshot.
func overlapping() []Farm {
	return farms(
		Farm{Name: "a", Allotted: 45, Want: 15, StartAt: 0, ThinkMs: 10},
		Farm{Name: "b", Allotted: 35, Want: 15, StartAt: 1, ThinkMs: 10})
}

func TestSnapshotIsolationAloneLetsBothFarmsBreakTheLimit(t *testing.T) {
	out, m := run(Config{}, overlapping())
	if !out.Results[0].Granted || !out.Results[1].Granted || !slices.Equal(out.Totals, []int64{80, 95, 110}) || Correct(*out) {
		t.Fatalf("%+v totals %v", out.Results, out.Totals)
	}
	if slices.Contains(m.tags, "register:abort") {
		t.Fatal("a register without tracking aborted a commit")
	}
}

func TestReadTrackingAbortsTheMiddleOfTheDangerousPair(t *testing.T) {
	out, m := run(Config{Track: true}, overlapping())
	if !slices.Equal(out.Totals, []int64{80, 95}) || !Correct(*out) || out.Aborts != 1 {
		t.Fatalf("%+v totals %v aborts %d", out.Results, out.Totals, out.Aborts)
	}
	if !out.Results[0].Granted || !out.Results[1].Declined || out.Results[1].ReadTotal != 95 || out.Results[1].Aborts != 1 {
		t.Fatalf("%+v", out.Results)
	}
	if !slices.Contains(m.tags, "register:abort") {
		t.Fatal("no abort mark")
	}
}

func TestReadTrackingDoesNotAbortFarmsThatDoNotOverlap(t *testing.T) {
	out, _ := run(Config{Track: true}, farms(
		Farm{Name: "a", Allotted: 30, Want: 15, StartAt: 0, ThinkMs: 5},
		Farm{Name: "b", Allotted: 30, Want: 15, StartAt: 300, ThinkMs: 5}))
	if out.Aborts != 0 || !out.Results[0].Granted || !out.Results[1].Granted {
		t.Fatalf("%+v aborts %d", out.Results, out.Aborts)
	}
}

// registerWith builds a register on its own with the given rows, for tests that drive it by hand.
func registerWith(cfg Config, values ...int64) (*register, *fakeNet) {
	n := &fakeNet{}
	out := &Outcome{}
	r := &register{net: n, mark: &fakeMarker{}, cfg: cfg, out: out}
	for _, v := range values {
		r.rows = append(r.rows, []version{{value: v}})
	}
	n.AddNode(registerNode, r)
	n.AddNode("a", &sinkHandler{})
	n.AddNode("b", &sinkHandler{})
	return r, n
}

type sinkHandler struct{ got []any }

func (s *sinkHandler) Receive(_ string, msg any) { s.got = append(s.got, msg) }

func TestTwoWritesToOneRowClashEvenWithoutTracking(t *testing.T) {
	r, n := registerWith(Config{}, 10, 10)
	r.Receive("a", beginReq{Reads: []int{0, 1}})
	r.Receive("b", beginReq{Reads: []int{0, 1}})
	r.Receive("a", commitReq{Txn: 1, Write: true, Row: 0, Value: 11})
	r.Receive("b", commitReq{Txn: 2, Write: true, Row: 0, Value: 12})
	last := n.sent[len(n.sent)-1].(commitResp)
	if last.OK || r.latest(0).value != 11 {
		t.Fatalf("second commit to row 0: %+v, row 0 holds %d", last, r.latest(0).value)
	}
}

func TestAReaderThatWritesNothingNeverCausesAnAbort(t *testing.T) {
	r, n := registerWith(Config{Track: true}, 10, 10)
	r.Receive("a", beginReq{Reads: []int{0, 1}})
	r.Receive("b", beginReq{Reads: []int{0, 1}})
	r.Receive("a", commitReq{Txn: 1}) // a read only
	r.Receive("b", commitReq{Txn: 2, Write: true, Row: 1, Value: 12})
	if last := n.sent[len(n.sent)-1].(commitResp); !last.OK {
		t.Fatal("a commit with only an in-edge was aborted")
	}
}

func TestAFarmGivesUpAfterTooManyAborts(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	out := &Outcome{Results: make([]Result, 1)}
	p := &farm{idx: 0, f: Farm{Name: "a"}, net: n, clock: c, mark: m, out: out}
	n.AddNode("a", p)
	n.AddNode(registerNode, &sinkHandler{})
	for i := 0; i <= maxRestarts; i++ {
		p.restart()
	}
	if !out.Results[0].GaveUp || out.Results[0].Aborts != maxRestarts+1 {
		t.Fatalf("%+v", out.Results[0])
	}
}

func TestSimulatedWorldBreaksTheLimitWithoutTrackingAndKeepsItWith(t *testing.T) {
	without, _ := Scenario(exampleSeed, Config{})
	if Correct(*without) || without.Totals[len(without.Totals)-1] != 110 {
		t.Fatalf("without tracking: totals %v", without.Totals)
	}
	with, _ := Scenario(exampleSeed, Config{Track: true})
	if !Correct(*with) || with.Totals[len(with.Totals)-1] != 95 || with.Aborts != 1 {
		t.Fatalf("with tracking: totals %v aborts %d", with.Totals, with.Aborts)
	}
}

// The dangerous pair is built by hand: txn 1 reads rows 0 and 1 and ends read-only, txn 2 writes row 0,
// txn 3 read row 0 and now writes row 1.
func pivotRegister(readsOf1 []int) (*register, *fakeNet) {
	r, n := registerWith(Config{Track: true}, 10, 10, 10)
	r.Receive("a", beginReq{Reads: readsOf1})
	r.Receive("b", beginReq{Reads: []int{2}})
	r.Receive("b", beginReq{Reads: []int{0}})
	r.Receive("b", commitReq{Txn: 2, Write: true, Row: 0, Value: 11})
	return r, n
}

func TestTheDeclaredReadSetDecidesWhoIsAPivot(t *testing.T) {
	// txn 1 declares rows 0 and 1; txn 3 read row 0 (written by txn 2) and writes row 1: a pivot.
	r, n := pivotRegister([]int{0, 1})
	r.Receive("b", commitReq{Txn: 3, Write: true, Row: 1, Value: 11})
	if n.sent[len(n.sent)-1].(commitResp).OK {
		t.Fatal("the pivot committed")
	}
	// txn 1 declares only row 2: nobody read row 1, so the same commit is safe.
	r, n = pivotRegister([]int{2})
	r.Receive("b", commitReq{Txn: 3, Write: true, Row: 1, Value: 11})
	if !n.sent[len(n.sent)-1].(commitResp).OK {
		t.Fatal("a commit was aborted although no concurrent transaction declared reading its row")
	}
}

func TestAReadOnlyTransactionCommitsAndTheLaterPivotStillAborts(t *testing.T) {
	r, n := pivotRegister([]int{0, 1})
	r.Receive("a", commitReq{Txn: 1}) // the read-only transaction ends first
	if !n.sent[len(n.sent)-1].(commitResp).OK {
		t.Fatal("the read-only commit was refused")
	}
	r.Receive("b", commitReq{Txn: 3, Write: true, Row: 1, Value: 11})
	if n.sent[len(n.sent)-1].(commitResp).OK {
		t.Fatal("the pivot committed after a read-only reader finished")
	}
}
