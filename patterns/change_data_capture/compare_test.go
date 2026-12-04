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

func TestCorrectNeedsASettledRunWithMatchingPrices(t *testing.T) {
	if !Correct(Outcome{DBValue: 5, CacheValue: 5, Settled: true}) {
		t.Fatal("matching prices were rejected")
	}
	if Correct(Outcome{DBValue: 5, CacheValue: 6, Settled: true}) {
		t.Fatal("different prices were accepted")
	}
	if Correct(Outcome{DBValue: 5, CacheValue: 5}) {
		t.Fatal("a run that never settled was accepted")
	}
}

func TestCasesAreStableAndOnlyFaultCasesCarryFaults(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "c01" || cs[39].ID != "c40" || cs[0].Seed != firstSeed {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		n := len(caseOptions(c).Faults)
		if c.Fault {
			faults++
			if n < 4 {
				t.Errorf("%s is a fault case with %d faults", c.ID, n)
			}
		} else if n != 0 || param(c, paramGap) != quietGapMs {
			t.Errorf("%s is a no-fault case with %d faults and a gap of %d", c.ID, n, param(c, paramGap))
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestDrawnRacesStayInTheStatedRanges(t *testing.T) {
	lossy := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		if g := param(c, paramGap); g < 0 || g > gapHi {
			t.Fatalf("seed %d: gap %d", seed, g)
		}
		for _, name := range []string{paramDB1, paramCache1, paramDB2, paramCache2} {
			if d := param(c, name); d < delayLo || d > delayHi {
				t.Fatalf("seed %d: %s is %d", seed, name, d)
			}
		}
		lossy += int(param(c, paramLossy))
	}
	if lossy < 50 || lossy > 110 {
		t.Errorf("%d of 200 draws lose messages, want about 80", lossy)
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

func TestACacheThatNeverChangedHasNoChangeTime(t *testing.T) {
	spec := pattern{}.Comparison()
	spec.Run = func(c compare.Case, with bool) compare.Arm {
		a := runCase(c, with)
		if c.ID == "c01" {
			a.Absent[1] = true
		}
		return a
	}
	r, err := compare.Results(spec)
	if err != nil {
		t.Fatal(err)
	}
	if n := r.Arms.With.All.Metrics[1].N; n != 39 {
		t.Fatalf("change-time values: %d, want 39 ", n)
	}
}

func TestTheLogArmAgreesInEveryCaseAndTheDualWriteDoesNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the log arm disagreed in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("the dual write never failed, so the comparison teaches nothing")
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm disagreed with no fault")
	}
	if w.All.Acked != 2*w.All.Cases {
		t.Errorf("the log arm applied %d of %d changes", w.All.Acked, 2*w.All.Cases)
	}
}

func TestEverySeedFromOneToTwoHundredCatchesUp(t *testing.T) {
	failed := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{ID: "x", Seed: seed, Fault: true, Params: drawParams(seed, true)}
		if a := armFor(c, true, 0); !a.Correct || a.Err != "" {
			failed++
		}
	}
	if failed != 0 {
		t.Fatalf("the log arm disagreed in %d of 200 seeds", failed)
	}
}
