package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsAnAnswerFromANonOwner(t *testing.T) {
	bad := Outcome{Events: []Event{
		{Kind: evGain, Node: "hut-2", Row: 1}, {Kind: evLose, Node: "hut-2", Row: 1}, {At: 9, Kind: evAnswer, Node: "hut-2", Row: 1},
	}}
	if Correct(bad) {
		t.Fatal("an answer after the hut gave the row up was accepted")
	}
}

func TestCorrectAcceptsOwnerAnswersAndNoAnswers(t *testing.T) {
	ok := Outcome{Events: []Event{{Kind: evGain, Node: "hut-2", Row: 1}, {Kind: evAnswer, Node: "hut-2", Row: 1}}}
	if !Correct(ok) || !Correct(Outcome{}) {
		t.Fatal("a correct outcome was rejected")
	}
}

func TestProgressCountsAnsweredReadsAndTheBooking(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{WriteAcked: true}) != 1 ||
		progress(Outcome{WriteAcked: true, Reads: make([]ReadRecord, 3)}) != 4 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != caseCount || cs[0].ID != "r01" || cs[39].ID != "r40" || cs[0].Seed != firstSeed {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		at, _ := c.Param(paramMoveAt)
		switch {
		case c.Fault:
			faults++
			if at < moveFromMs || at > moveToMs {
				t.Errorf("%s moves at %d", c.ID, at)
			}
		case at != 0 || len(caseFaults(c)) != 0:
			t.Errorf("%s is a no-fault case with a move or a fault", c.ID)
		}
	}
	if faults != faultCaseCount {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestEveryDrawnMoveIsInRangeAndBothSlowSettingsOccur(t *testing.T) {
	slow, fast := 0, 0
	for seed := uint64(1); seed <= 200; seed++ {
		ps := drawParams(seed, true)
		c := compare.Case{Params: ps}
		at, _ := c.Param(paramMoveAt)
		if at < moveFromMs || at > moveToMs {
			t.Fatalf("seed %d moves at %d", seed, at)
		}
		if s, _ := c.Param(paramSlow); s == 1 {
			slow++
		} else {
			fast++
		}
	}
	if slow == 0 || fast == 0 {
		t.Fatalf("slow %d, fast %d", slow, fast)
	}
}

func TestNoReadAnsweredMeansNoReadTime(t *testing.T) {
	if _, ok := slowestRead(Outcome{}); ok {
		t.Fatal("no read has a time")
	}
	ms, ok := slowestRead(Outcome{Reads: []ReadRecord{{SentAt: 10, DoneAt: 25}, {SentAt: 20, DoneAt: 70}}})
	if !ok || ms != 50 {
		t.Fatalf("%d, %v", ms, ok)
	}
}

func TestEventCapMakesTheArmAnError(t *testing.T) {
	c := (pattern{}).Comparison().Cases[0]
	capped := armFor(c, true, 5)
	if capped.Err == "" || capped.Events != 5 {
		t.Fatalf("%+v", capped)
	}
	if free := armFor(c, true, 0); free.Err != "" || free.Events <= 5 {
		t.Fatalf("%+v", free)
	}
}

func TestCheckingHutsAreAlwaysCorrectAndPlainHutsAreNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the checking arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct >= wo.Fault.Cases {
		t.Error("the plain arm never failed, so the comparison teaches nothing")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no rebalance")
	}
	if w.All.Errors != 0 || wo.All.Errors != 0 {
		t.Errorf("errors: %d and %d", w.All.Errors, wo.All.Errors)
	}
}

func TestTheCostOfTheCheckShowsInMessagesAndReadTime(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"messages", "slowest_read_ms"} {
		with, without := r.Arms.With.Fault.Metrics[i], r.Arms.Without.Fault.Metrics[i]
		if with.Name != name || with.Max <= without.Max {
			t.Errorf("%s: with max %d, without max %d", name, with.Max, without.Max)
		}
	}
}
