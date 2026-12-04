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

// received is the records of one kind that a worker was sent, in order.
func (n *fakeNet) received(worker string, left bool) []Rec {
	var recs []Rec
	for _, s := range n.sends {
		if m, ok := s.msg.(recordMsg); ok && s.to == worker && m.Left == left {
			recs = append(recs, m.Rec)
		}
	}
	return recs
}

type fakeMarks struct {
	tags    []string
	results []string
}

func (m *fakeMarks) Mark(_, tag string)          { m.tags = append(m.tags, tag) }
func (m *fakeMarks) Result(_, name, data string) { m.results = append(m.results, name+" "+data) }

// loansOf builds loan records: count loans for the hot key, then one loan for each of the other keys.
func loansOf(hotKey int64, hotCount int, others ...int64) []Rec {
	var loans []Rec
	for i := 0; i < hotCount; i++ {
		loans = append(loans, Rec{Key: hotKey, Val: int64(100 + i)})
	}
	for i, k := range others {
		loans = append(loans, Rec{Key: k, Val: int64(500 + i)})
	}
	return loans
}

func booksOf(keys ...int64) []Rec {
	var books []Rec
	for _, k := range keys {
		books = append(books, Rec{Key: k, Val: 1000 + k})
	}
	return books
}

func TestJoinRowsPairsEveryLoanWithItsBookAndDropsOrphans(t *testing.T) {
	rows := joinRows(booksOf(3, 1, 2), []Rec{{Key: 2, Val: 7}, {Key: 9, Val: 8}, {Key: 2, Val: 9}})
	want := []Pair{{Key: 2, Left: 1002, Right: 7}, {Key: 2, Left: 1002, Right: 9}}
	if !SamePairs(rows, want) {
		t.Fatalf("rows %v, want %v", rows, want)
	}
}

func TestHotKeysNamesAKeyWithMoreThanAFairShare(t *testing.T) {
	// 40 loans over 4 workers: a fair share is 10. Key 5 has 24 loans, every other key one.
	loans := loansOf(5, 24, 1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17)
	if got := hotKeys(loans, 4); !slices.Equal(got, []int64{5}) {
		t.Fatalf("hot keys %v, want [5]", got)
	}
}

func TestHotKeysIsEmptyWhenNoKeyHasMoreThanAFairShare(t *testing.T) {
	var loans []Rec
	for i := 0; i < 40; i++ {
		loans = append(loans, Rec{Key: int64(i % 20)})
	}
	if got := hotKeys(loans, 4); len(got) != 0 {
		t.Fatalf("hot keys %v, want none", got)
	}
}

func TestPlainHashingSendsEveryLoanOfAKeyToOneWorker(t *testing.T) {
	n := &fakeNet{}
	Run(n, &fakeMarks{}, Config{Workers: 4}, booksOf(5, 6), loansOf(5, 20, 6))
	busy := 0
	for i := 1; i <= 4; i++ {
		for _, r := range n.received(workerName(i), false) {
			if r.Key == 5 {
				busy++
				if i != ownerOf(5, 4)+1 {
					t.Fatalf("a loan of key 5 went to worker %d", i)
				}
			}
		}
	}
	if busy != 20 {
		t.Fatalf("loans of key 5 delivered: %d", busy)
	}
}

func TestSaltingDealsHotLoansEvenlyAndCopiesTheBookToEveryWorker(t *testing.T) {
	n, marks := &fakeNet{}, &fakeMarks{}
	out := Run(n, marks, Config{Workers: 4, Salt: true}, booksOf(5, 6), loansOf(5, 24, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16))
	if !slices.Equal(out.HotKeys, []int64{5}) {
		t.Fatalf("hot keys %v", out.HotKeys)
	}
	for i := 1; i <= 4; i++ {
		hotLoans := 0
		for _, r := range n.received(workerName(i), false) {
			if r.Key == 5 {
				hotLoans++
			}
		}
		if hotLoans != 6 {
			t.Errorf("worker %d got %d hot loans, want 6", i, hotLoans)
		}
		if got := n.received(workerName(i), true); !slices.ContainsFunc(got, func(r Rec) bool { return r.Key == 5 }) {
			t.Errorf("worker %d has no copy of book 5", i)
		}
	}
	if out.Replicated != 3 {
		t.Fatalf("extra copies %d, want 3", out.Replicated)
	}
	if !slices.Equal(marks.tags[:2], []string{"sample", "shuffle"}) {
		t.Fatalf("marks %v", marks.tags)
	}
}

func TestEveryWorkerReportsAndTheLastMarksJoined(t *testing.T) {
	n, marks := &fakeNet{}, &fakeMarks{}
	out := Run(n, marks, Config{Workers: 3}, booksOf(1, 2, 3), loansOf(1, 2, 2, 3))
	if out.Finished != 3 || marks.tags[len(marks.tags)-1] != "joined" || len(marks.results) != 3 {
		t.Fatalf("finished %d, marks %v, results %v", out.Finished, marks.tags, marks.results)
	}
}

func TestSimulatedWorldSaltingLowersTheBusiestWorkerAndKeepsTheRows(t *testing.T) {
	plain, _ := Scenario(exampleConfig(false), 0)
	salted, _ := Scenario(exampleConfig(true), 0)
	books, loans := Inputs(sim.NewWorld(exampleSeed, sim.Options{}).Stream("workload"), exampleConfig(false))
	want := AllPairs(books, loans)
	if !SamePairs(plain.Pairs, want) || !SamePairs(salted.Pairs, want) {
		t.Fatal("an arm returned the wrong rows")
	}
	if slices.Max(salted.Load) >= slices.Max(plain.Load) {
		t.Fatalf("busiest: plain %d, salted %d", slices.Max(plain.Load), slices.Max(salted.Load))
	}
	if salted.Replicated != exampleWorkers-1 || plain.Replicated != 0 {
		t.Fatalf("copies: plain %d, salted %d", plain.Replicated, salted.Replicated)
	}
}
