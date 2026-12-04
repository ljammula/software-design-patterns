package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsANewThenOldPair(t *testing.T) {
	bad := Outcome{Ops: []Op{w(0, 100, red), r(10, 20, red), r(30, 40, green)}}
	if Correct(bad) {
		t.Fatal("a read that went back to the old value was accepted")
	}
}

func TestCorrectAcceptsOrderedAndUnfinishedHistories(t *testing.T) {
	ok := []Outcome{
		{},
		{Ops: []Op{w(0, 10, red), r(20, 30, red)}},
		{Ops: []Op{pendingWrite(0, red), r(10, 20, green)}},
	}
	for i, o := range ok {
		if !Correct(o) {
			t.Errorf("outcome %d was rejected", i)
		}
	}
}

func TestProgressCountsReturnedOperations(t *testing.T) {
	o := Outcome{Ops: []Op{w(0, 1, red), pendingWrite(0, red), r(0, 1, red), {Client: "r"}}}
	if progress(o) != 2 {
		t.Fatalf("progress %d", progress(o))
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != caseCount || cs[0].ID != "l01" || cs[39].ID != "l40" || cs[0].Seed != firstSeed {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		if c.Fault {
			faults++
		} else if len(caseFaults(c)) != 0 {
			t.Errorf("%s is a no-fault case with faults", c.ID)
		}
	}
	if faults != faultCaseCount {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestEveryFaultCaseCarriesAFaultAndStaysInRange(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Seed: seed, Fault: true, Params: drawParams(seed, true)}
		fs := caseFaults(c)
		if len(fs) < 2 {
			t.Fatalf("seed %d: %d faults", seed, len(fs))
		}
		a, b := paramValue(c, paramLateA), paramValue(c, paramLateB)
		if a == b || a < 1 || a > posts || b < 1 || b > posts {
			t.Fatalf("seed %d: late posts %d and %d", seed, a, b)
		}
		for i := 0; i < readerCount; i++ {
			if s := paramValue(c, startParam(i)); s < readFromMs || s > readToMs {
				t.Fatalf("seed %d: reader %d starts at %d", seed, i, s)
			}
		}
	}
}

func TestQuietCasesStartReadsAfterTheWriteHasSpread(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Seed: seed, Params: drawParams(seed, false)}
		for i := 0; i < readerCount; i++ {
			if s := paramValue(c, startParam(i)); s < quietFromMs || s > quietToMs {
				t.Fatalf("seed %d: reader %d starts at %d", seed, i, s)
			}
		}
	}
}

func TestNoReadFinishedMeansNoReadTime(t *testing.T) {
	if _, ok := slowestRead(Outcome{Ops: []Op{w(0, 5, red), {Client: "r", Start: 3}}}); ok {
		t.Fatal("an unfinished read has a time")
	}
	ms, ok := slowestRead(Outcome{Ops: []Op{r(0, 12, red), r(5, 30, red), w(0, 99, red)}})
	if !ok || ms != 25 {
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

func TestWriteBackIsAlwaysLinearizableAndPlainReadsAreNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the write-back arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct >= wo.Fault.Cases {
		t.Error("the plain arm never failed, so the comparison teaches nothing")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != w.All.Attempted || wo.All.Acked != wo.All.Attempted {
		t.Errorf("an operation did not return: with %d of %d, without %d of %d", w.All.Acked, w.All.Attempted, wo.All.Acked, wo.All.Attempted)
	}
}

func TestWriteBackAlwaysHoldsOnSeedsOneToTwoHundred(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{ID: "p", Seed: seed, Fault: true, Params: drawParams(seed, true)}
		if arm := armFor(c, true, 0); !arm.Correct || arm.Err != "" {
			t.Fatalf("seed %d: %+v", seed, arm)
		}
	}
}

func TestWriteBackCostsExtraMessagesAndTime(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	for i := range r.Metrics {
		with, without := r.Arms.With.All.Metrics[i], r.Arms.Without.All.Metrics[i]
		if with.Median <= without.Median {
			t.Errorf("%s: with median %d, without median %d", with.Name, with.Median, without.Median)
		}
	}
}
