package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsATotalOverTheLimitAfterAnyCommit(t *testing.T) {
	if Correct(Outcome{Totals: []int64{80, 95, 110}}) {
		t.Fatal("a total of 110 was accepted")
	}
	if Correct(Outcome{Totals: []int64{80, 101, 95}}) {
		t.Fatal("a limit broken mid-run was accepted because the end was fine")
	}
}

func TestCorrectAcceptsTotalsUpToTheLimit(t *testing.T) {
	if !Correct(Outcome{Totals: []int64{80, 95, 100}}) {
		t.Fatal("a total of exactly 100 was rejected")
	}
}

func TestProgressCountsFarmsThatGotAnAnswer(t *testing.T) {
	o := Outcome{Results: []Result{{Granted: true}, {Declined: true}, {GaveUp: true}}}
	if progress(o) != 2 || progress(Outcome{}) != 0 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "s01" || cs[39].ID != "s40" || cs[0].Seed != 10001 || cs[39].Seed != 10040 {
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
		if len(caseFaults(c)) == 1 {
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
		for i, f := range caseFarms(c) {
			if f.StartAt != int64(i)*calmGapMs {
				t.Errorf("%s: farm %d starts at %d", c.ID, i, f.StartAt)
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

func TestReadTrackingKeepsTheLimitAndSnapshotIsolationAloneBreaksIt(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the tracking arm broke the limit in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("snapshot isolation alone never broke the limit, so the comparison teaches nothing")
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm broke the limit with no overlap")
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("the tracking arm answered %d of %d farms", w.All.Acked, w.All.Attempted)
	}
}
