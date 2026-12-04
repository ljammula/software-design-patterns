package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsAPermitAtOneOfficeOnly(t *testing.T) {
	for _, o := range []Outcome{
		{Final: [2]string{committed, ""}},
		{Final: [2]string{"", committed}},
		{Final: [2]string{committed, aborted}},
		{Final: [2]string{aborted, committed}},
	} {
		if Correct(o) {
			t.Errorf("%v was accepted", o.Final)
		}
	}
}

func TestCorrectAcceptsABothOrNeitherOutcome(t *testing.T) {
	for _, o := range []Outcome{
		{Final: [2]string{committed, committed}},
		{Final: [2]string{aborted, aborted}},
		{Final: [2]string{aborted, ""}},
		{},
	} {
		if !Correct(o) {
			t.Errorf("%v was rejected", o.Final)
		}
	}
}

func TestProgressCountsOfficesThatDecided(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{Final: [2]string{committed, ""}}) != 1 || progress(Outcome{Final: [2]string{aborted, aborted}}) != 2 {
		t.Fatal("progress miscounts")
	}
}

func TestBlockedMsIsTheLongestPreparedWait(t *testing.T) {
	o := Outcome{PreparedAt: [2]int64{5, 10}, DecidedAt: [2]int64{50, 30}}
	if got := BlockedMs(o, 1000); got != 45 {
		t.Fatalf("got %d, want 45", got)
	}
	undecided := Outcome{PreparedAt: [2]int64{5, 0}}
	if got := BlockedMs(undecided, 1000); got != 995 {
		t.Fatalf("an office that never decided: got %d, want 995", got)
	}
	if got := BlockedMs(Outcome{}, 1000); got != 0 {
		t.Fatalf("an office that never prepared waited %d", got)
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "t01" || cs[39].ID != "t40" || cs[0].Seed != 11001 || cs[39].Seed != 11040 {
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

func TestEveryFaultCaseCarriesACrash(t *testing.T) {
	for _, c := range (pattern{}).Comparison().Cases {
		if c.Fault && !hasCrash(c) {
			t.Errorf("%s is a fault case with no crash", c.ID)
		}
	}
	forced := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		if !hasCrash(c) {
			t.Fatalf("seed %d drew no crash", seed)
		}
		if desk, _ := c.Param(paramDeskCrash); desk > 0 && len(caseFaults(c)) == 1 {
			forced++
		}
	}
	if forced == 0 {
		t.Error("no seed exercised the forced desk crash alone")
	}
}

func hasCrash(c compare.Case) bool {
	for _, name := range []string{paramDeskCrash, paramRoadsCrash, paramParksCrash} {
		if at, _ := c.Param(name); at > 0 {
			return true
		}
	}
	return false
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

func TestTwoPhaseCommitAgreesInEveryCaseAndTheSimpleDeskSplitsSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("two-phase commit split the offices in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("the simple desk never split the offices, so the comparison teaches nothing")
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm split the offices with no crash")
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("two-phase commit left %d of %d offices undecided", w.All.Attempted-w.All.Acked, w.All.Attempted)
	}
}

func TestTheCostOfTwoPhaseCommitIsMessagesSyncsAndWaiting(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"messages", "disk_syncs", "blocked_ms"} {
		w, wo := r.Arms.With.NoFault.Metrics[i], r.Arms.Without.NoFault.Metrics[i]
		if w.Name != name || w.Median <= wo.Median {
			t.Errorf("%s: with %d, without %d", name, w.Median, wo.Median)
		}
	}
}
