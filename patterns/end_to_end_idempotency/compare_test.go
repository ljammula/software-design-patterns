package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectIsTheSumOfDistinctIntents(t *testing.T) {
	if !Correct(Outcome{Final: 12, Intended: 12}) {
		t.Fatal("equal total rejected")
	}
	for _, o := range []Outcome{{Final: 13, Intended: 12}, {Final: 11, Intended: 12}, {Final: 0, Intended: 12}} {
		if Correct(o) {
			t.Errorf("%+v accepted", o)
		}
	}
}

func TestCasesAreStableAndEveryFaultCaseCarriesAFault(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "i01" || cs[39].ID != "i40" || cs[0].Seed != 7001 || cs[39].Seed != 7040 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		if c.Fault {
			faults++
			if len(caseFaults(c)) == 0 {
				t.Errorf("%s is a fault case with no fault", c.ID)
			}
		} else if len(caseFaults(c)) != 0 {
			t.Errorf("%s is a no-fault case with faults", c.ID)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
	forced := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		if len(caseFaults(c)) == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		if n, _ := c.Param(paramDrop); n == 0 {
			forced++
		}
	}
	if forced == 0 {
		t.Error("no seed exercised the crash-only path")
	}
}

func TestIntentsAreDrawnFromTheSeedInRange(t *testing.T) {
	a, b := intentsFor(7001), intentsFor(7001)
	if len(a) != intentCount || !sliceEqual(a, b) {
		t.Fatalf("%v %v", a, b)
	}
	for seed := uint64(1); seed <= 50; seed++ {
		for _, km := range intentsFor(seed) {
			if km < 1 || km > 9 {
				t.Fatalf("seed %d drew %d km", seed, km)
			}
		}
	}
}

func sliceEqual(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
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

func TestStoredIdsKeepTheTotalRightInEveryCaseAndPlainAddingDoesNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the stored-id arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm was wrong with no fault")
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("plain adding never failed, so the comparison teaches nothing")
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("the stored-id arm left intents unanswered: %d of %d", w.All.Acked, w.All.Attempted)
	}
}

func TestACrashBetweenStoringAndAnsweringDoublesOnlyWithoutAnId(t *testing.T) {
	c := compare.Case{Seed: 1, Fault: true, Params: []compare.Param{{Name: paramCrash, Value: 2}, {Name: paramDrop, Value: 0}, {Name: paramLoss, Value: 0}}}
	if fs := caseFaults(c); len(fs) != 1 || fs[0].Kind != sim.FaultCrash || fs[0].T0 != 515 {
		t.Fatalf("faults %+v", fs)
	}
	if armFor(c, false, 0).Correct || !armFor(c, true, 0).Correct {
		t.Fatal("the crash did not separate the arms")
	}
}
