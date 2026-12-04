package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type sent struct {
	to  string
	msg any
}

// fakeNet delivers synchronously and records every send.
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

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, sent{to, msg})
	n.handlers[to].Receive(from, msg)
}

type timer struct {
	at   int64
	node string
	fn   func()
}

// fakeClock runs timers in time order when told to. A test crashes a node by dropping its timers.
type fakeClock struct {
	now    int64
	timers []timer
}

func (c *fakeClock) Now() int64 { return c.now }

func (c *fakeClock) After(node string, ms int64, fn func()) {
	c.timers = append(c.timers, timer{c.now + ms, node, fn})
}

// runUntil fires every timer due at or before t, earliest first.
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

// crash drops every pending timer of a node, as a crash does.
func (c *fakeClock) crash(node string) {
	c.timers = slices.DeleteFunc(c.timers, func(t timer) bool { return t.node == node })
}

type fakeMarks struct{ tags []string }

func (m *fakeMarks) Mark(_, tag string) { m.tags = append(m.tags, tag) }

func setup(publish bool, readAt ...int64) (*Outcome, *fakeNet, *fakeClock, *fakeMarks) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarks{}
	return Run(n, c, m, Config{Publish: publish, Sheets: 5, ReadAt: readAt}), n, c, m
}

// threeSheetsBy is a time at which the job has had its first three sheets confirmed and not the fourth.
const threeSheetsBy = 3*stepMs + 1

func TestOverwritingInPlaceShowsAMixWhenTheJobStopsPartWay(t *testing.T) {
	out, _, c, _ := setup(false, 200)
	c.runUntil(threeSheetsBy)
	c.crash(jobNode)
	c.runUntil(300)
	if len(out.Reads) != 1 || !slices.Equal(out.Reads[0].Editions, []int64{2, 2, 2, 1, 1}) || out.Reads[0].Whole() {
		t.Fatalf("reads %+v, want a mix of editions", out.Reads)
	}
}

func TestANewFolderKeepsTheOldEditionWholeWhenTheJobStopsPartWay(t *testing.T) {
	out, n, c, _ := setup(true, 200)
	c.runUntil(threeSheetsBy)
	c.crash(jobNode)
	c.runUntil(300)
	if len(out.Reads) != 1 || !slices.Equal(out.Reads[0].Editions, []int64{1, 1, 1, 1, 1}) {
		t.Fatalf("reads %+v, want the whole old edition", out.Reads)
	}
	for _, s := range n.sends {
		if _, moved := s.msg.(pointerReq); moved {
			t.Fatal("the pointer moved before the last sheet was written")
		}
	}
}

func TestThePointerMovesOnceAndOnlyAfterEverySheet(t *testing.T) {
	out, n, c, _ := setup(true)
	c.runUntil(1000)
	var kinds []string
	for _, s := range n.sends {
		switch s.msg.(type) {
		case writeReq:
			kinds = append(kinds, "sheet")
		case pointerReq:
			kinds = append(kinds, "pointer")
		}
	}
	want := []string{"sheet", "sheet", "sheet", "sheet", "sheet", "pointer"}
	if !slices.Equal(kinds, want) || !out.Published {
		t.Fatalf("job sent %v, published %v", kinds, out.Published)
	}
	if out.Files != 10 {
		t.Fatalf("files stored %d, want both editions (10)", out.Files)
	}
}

func TestAfterARestartTheJobBeginsAgainFromTheFirstSheet(t *testing.T) {
	out, n, c, _ := setup(false, 900)
	c.runUntil(threeSheetsBy)
	c.crash(jobNode)
	before := len(n.sends)
	n.handlers[jobNode].(sim.Restarter).Restart()
	c.runUntil(1000)
	first, ok := n.sends[before].msg.(writeReq)
	if !ok || first.Path != "sheet-1" {
		t.Fatalf("first send after the restart: %+v", n.sends[before])
	}
	if !out.Published || len(out.Reads) != 1 || !out.Reads[0].Whole() || out.Reads[0].Editions[0] != newEdition {
		t.Fatalf("outcome %+v", *out)
	}
}

func TestAnAckFromAnEarlierAttemptIsIgnored(t *testing.T) {
	_, n, c, _ := setup(false)
	c.runUntil(threeSheetsBy)
	c.crash(jobNode)
	n.handlers[jobNode].(sim.Restarter).Restart()
	j := n.handlers[jobNode].(*job)
	j.Receive(storeNode, writeAck{Seq: j.seq - 1})
	if j.next != 0 {
		t.Fatalf("an old ack moved the job to sheet %d", j.next)
	}
}

func TestReadIsWholeOnlyWhenEverySheetIsFromOneEdition(t *testing.T) {
	cases := []struct {
		eds   []int64
		whole bool
	}{
		{[]int64{1, 1, 1}, true}, {[]int64{2, 2, 2}, true}, {[]int64{2, 1, 1}, false}, {[]int64{1, 1, 2}, false}, {nil, false},
	}
	for _, tc := range cases {
		if got := (Read{Editions: tc.eds}).Whole(); got != tc.whole {
			t.Errorf("%v: whole=%v", tc.eds, got)
		}
	}
}

func TestStagesAreMarkedOnceEach(t *testing.T) {
	_, _, c, m := setup(true, 500, 600)
	c.runUntil(1000)
	if !slices.Equal(m.tags, []string{"write", "published", "read"}) {
		t.Fatalf("marks %v", m.tags)
	}
}

func TestSimulatedWorldInPlaceIsMixedAndTheNewFolderIsWhole(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleFaults(), 0)
	with, _ := Scenario(exampleSeed, exampleConfig(true), exampleFaults(), 0)
	if Correct(*without, 2) || !Correct(*with, 2) {
		t.Fatalf("without %+v, with %+v", *without, *with)
	}
	if !without.Published || !with.Published {
		t.Fatal("the rerun should publish in both arms")
	}
}
