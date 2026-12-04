package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsALostUpdate(t *testing.T) {
	lost := Outcome{Final: 16, Acked: []int64{3, 4}}
	if Correct(lost) {
		t.Fatal("a tally below the acknowledged total was accepted")
	}
}

func TestCorrectRejectsATallyAboveTheAcknowledgedTotal(t *testing.T) {
	if Correct(Outcome{Final: 20, Acked: []int64{3, 4}}) {
		t.Fatal("an update applied but not acknowledged was accepted")
	}
}

func TestCorrectAcceptsEveryAcknowledgedUpdateKept(t *testing.T) {
	ok := []Outcome{
		{Final: 19, Acked: []int64{3, 4}},
		{Final: 15, Acked: []int64{3}}, // the other update gave up and was never acknowledged
		{Final: startTally},
	}
	for i, o := range ok {
		if !Correct(o) {
			t.Errorf("outcome %d was rejected", i)
		}
	}
}

func TestProgressCountsAcknowledgedUpdates(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{Acked: []int64{3, 4, 5}}) != 3 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "l01" || cs[39].ID != "l40" || cs[0].Seed != 9001 || cs[39].Seed != 9040 {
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
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestEveryFaultCaseCarriesAFault(t *testing.T) {
	for _, c := range (pattern{}).Comparison().Cases {
		if c.Fault && len(caseFaults(c)) == 0 {
			t.Errorf("%s is a fault case with no fault", c.ID)
		}
	}
	forced := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		if len(caseFaults(c)) == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		if s0, _ := c.Param(slowParam(0)); s0 > 0 && len(caseFaults(c)) == 1 {
			forced++
		}
	}
	if forced == 0 {
		t.Error("no seed exercised a single slow link")
	}
}

func TestNoFaultCasesNeverOverlapTheirWork(t *testing.T) {
	for _, c := range (pattern{}).Comparison().Cases {
		if c.Fault {
			continue
		}
		for i, h := range caseHelpers(c) {
			if h.StartAt != int64(i)*calmGapMs {
				t.Errorf("%s: helper %d starts at %d", c.ID, i, h.StartAt)
			}
		}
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

func TestTheCheckKeepsEveryUpdateAndTheSingleWriteLosesSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the checked arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("the unchecked arm never lost an update, so the comparison teaches nothing")
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm lost an update with no overlap")
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("the checked arm acknowledged %d of %d updates", w.All.Acked, w.All.Attempted)
	}
}

// A helper that gives up leaves its update out of the tally without losing it silently, so a case where
// one did would flatter the guard's "every acknowledged update is kept". None does in the 40 cases.
func TestNoHelperGivesUpInAnyCaseOfEitherArm(t *testing.T) {
	cases := (pattern{}).Comparison().Cases
	if len(cases) != caseCount {
		t.Fatalf("%d cases", len(cases))
	}
	for _, c := range cases {
		for _, with := range []bool{false, true} {
			if out, _ := outcomeFor(c, with, 0); out.GaveUp != 0 {
				t.Errorf("case %s (guard %v): %d helpers gave up", c.ID, with, out.GaveUp)
			}
		}
	}
}
