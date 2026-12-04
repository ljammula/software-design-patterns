package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestComparisonIsAValidSpec(t *testing.T) {
	if err := compare.Validate(pattern{}.Comparison()); err != nil {
		t.Fatal(err)
	}
}

func TestCorrectNeedsEveryReadingAtLeastOnce(t *testing.T) {
	if !Correct(Outcome{Stored: []int64{1, 2, 2, 3}}, 3) {
		t.Fatal("a repeat was rejected: at least once allows it")
	}
	if Correct(Outcome{Stored: []int64{1, 3}}, 3) {
		t.Fatal("a missing reading was accepted")
	}
	if Correct(Outcome{}, 3) {
		t.Fatal("storing nothing was accepted")
	}
}

func TestCasesAreStableAndNoFaultCasesHaveNoCrash(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "b01" || cs[39].ID != "b40" || cs[0].Seed != firstSeed {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		if c.Fault {
			faults++
			if len(caseFaults(c)) == 0 {
				t.Errorf("%s is a fault case without a crash", c.ID)
			}
		} else if len(caseFaults(c)) != 0 {
			t.Errorf("%s is a no-fault case with a crash", c.ID)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestADrawnSecondCrashStartsAfterTheFirstRestart(t *testing.T) {
	two := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		first, down1 := param(c, paramCrash1), param(c, paramDown1)
		if first < firstCrashLo || first > firstCrashHi || down1 < downLo || down1 > downHi {
			t.Fatalf("seed %d: first crash %d for %d", seed, first, down1)
		}
		if second := param(c, paramCrash2); second != 0 {
			two++
			if second < first+down1+gapLo || second > first+down1+gapHi {
				t.Fatalf("seed %d: second crash at %d overlaps the first (%d for %d)", seed, second, first, down1)
			}
		}
	}
	if two < 50 || two > 110 {
		t.Fatalf("a second crash in %d of 200 seeds, want about 40 percent", two)
	}
}

func TestEventCapMakesTheArmAnError(t *testing.T) {
	c := pattern{}.Comparison().Cases[0]
	capped := armFor(c, true, 5)
	if capped.Err == "" || capped.Events != 5 {
		t.Fatalf("%+v", capped)
	}
	if free := armFor(c, true, 0); free.Err != "" || free.Events <= 5 {
		t.Fatalf("%+v", free)
	}
}

func TestTheLogStoresEveryReadingAndTheQueueLosesSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the log arm lost readings in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm lost a reading with no fault")
	}
	if wo.Fault.Correct == wo.Fault.Cases || wo.Fault.Correct > wo.Fault.Cases/2 {
		t.Errorf("the queue was correct in %d of %d fault cases", wo.Fault.Correct, wo.Fault.Cases)
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("the log arm stored %d of %d readings", w.All.Acked, w.All.Attempted)
	}
	if w.All.Metrics[2].Max == 0 {
		t.Error("no case stored a reading twice, so the price of at least once is invisible")
	}
}
