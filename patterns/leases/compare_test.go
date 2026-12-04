package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func outcomeWith(ackAt int64, reads ...Read) Outcome { return Outcome{AckAt: ackAt, Reads: reads} }

func TestCorrectRejectsAStaleReadAfterTheAnswer(t *testing.T) {
	o := outcomeWith(100, Read{Start: 150, Done: true, Value: 80, Version: 1})
	if Correct(o) {
		t.Fatal("an old limit shown after the answer was accepted")
	}
}

func TestCorrectIgnoresReadsBeforeTheAnswerAndUnansweredReads(t *testing.T) {
	o := outcomeWith(100,
		Read{Start: 50, Done: true, Version: 1},   // started before the answer
		Read{Start: 100, Done: false, Version: 0}, // got no answer
		Read{Start: 150, Done: true, Version: 2},
		Read{Start: 200, Done: true, Version: 3})
	if !Correct(o) {
		t.Fatal("a read the guarantee does not cover was counted")
	}
}

func TestCorrectCountsAReadStartedAtTheMomentOfTheAnswer(t *testing.T) {
	if Correct(outcomeWith(100, Read{Start: 100, Done: true, Version: 1})) {
		t.Fatal("a read that started when the answer arrived was ignored")
	}
}

func TestCorrectAcceptsAnOutcomeWithNoAnswer(t *testing.T) {
	if !Correct(outcomeWith(0, Read{Start: 150, Done: true, Version: 1})) {
		t.Fatal("with no answer the guarantee does not apply")
	}
}

func TestProgressCountsTheAnswerAndTheAnsweredReads(t *testing.T) {
	o := outcomeWith(100, Read{Done: true}, Read{}, Read{Done: true})
	if progress(o) != 3 || progress(Outcome{}) != 0 {
		t.Fatalf("progress %d", progress(o))
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := (pattern{}).Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "l01" || cs[39].ID != "l40" || cs[0].Seed != firstSeed || cs[39].Seed != firstSeed+39 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		cut, _ := c.Param(paramCut)
		slow, _ := c.Param(paramSlow)
		if c.Fault {
			faults++
		} else if cut != 0 || slow != 0 || len(caseFaults(c)) != 0 {
			t.Errorf("%s is a no-fault case with faults", c.ID)
		}
	}
	if faults != faultCaseCount {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestEveryFaultCaseCarriesAFaultAndEveryChangeFallsBetweenReads(t *testing.T) {
	cutOnly, slowOnly := 0, 0
	for seed := uint64(1); seed <= 400; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		cut, _ := c.Param(paramCut)
		slow, _ := c.Param(paramSlow)
		if cut == 0 && slow == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		if slow < 0 || slow > maxSlow || cut < 0 || cut > maxCutMs {
			t.Fatalf("seed %d: cut %d slow %d outside the stated ranges", seed, cut, slow)
		}
		if writeAt, _ := c.Param(paramWriteAt); writeAt%readEveryMs != readEveryMs/2 {
			t.Fatalf("seed %d: the change is sent at %d, on a read", seed, writeAt)
		}
		if cut != 0 && slow == 0 {
			cutOnly++
		}
		if cut == 0 && slow != 0 {
			slowOnly++
		}
	}
	if cutOnly == 0 || slowOnly == 0 {
		t.Errorf("cut only %d times, slow clock only %d times", cutOnly, slowOnly)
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

func TestLeasesAreCorrectEverywhereAndKeepingTheCopyIsNot(t *testing.T) {
	r, err := compare.Results((pattern{}).Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the lease arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases || wo.Fault.Correct == 0 {
		t.Errorf("the keep-the-copy arm was correct in %d of %d fault cases; the "+
			"comparison should show both outcomes", wo.Fault.Correct, wo.Fault.Cases)
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.Fault.Acked >= wo.Fault.Acked {
		t.Errorf("the lease arm finished %d operations, the other %d: the lease should cost something", w.Fault.Acked, wo.Fault.Acked)
	}
}

func TestSweepAllowanceCoversDriftOnlyWhenItIsLongEnough(t *testing.T) {
	r, err := compare.Results((pattern{}).Comparison())
	if err != nil {
		t.Fatal(err)
	}
	rows := r.Sweep.Rows
	if len(rows) != len(allowances) {
		t.Fatalf("%d rows", len(rows))
	}
	if rows[0].Correct == rows[0].Cases {
		t.Error("an extra wait of 0 never failed, so the grid teaches nothing")
	}
	if last := rows[len(rows)-1]; last.Correct != last.Cases {
		t.Errorf("the longest extra wait was correct in %d of %d cases", last.Correct, last.Cases)
	}
	for i := 1; i < len(rows); i++ {
		if rows[i].Correct < rows[i-1].Correct {
			t.Errorf("a longer wait was correct less often: %+v then %+v", rows[i-1], rows[i])
		}
	}
}
