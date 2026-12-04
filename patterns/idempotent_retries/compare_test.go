package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func zones(applied []int, values []int64) Outcome {
	o := Outcome{}
	for i, minutes := range startMinutes {
		o.Zones = append(o.Zones, Zone{Before: minutes, Target: minutes + stepMin, Value: values[i], Applied: applied[i]})
	}
	return o
}

func TestCorrectRejectsADoubledChange(t *testing.T) {
	doubled := zones([]int{1, 2, 1}, []int64{25, 20, 35}) // zone 2 added twice
	if Correct(doubled) {
		t.Fatal("a zone that moved twice as far was accepted")
	}
}

func TestCorrectRejectsAChangeThatLeftTheWrongValue(t *testing.T) {
	if Correct(zones([]int{1, 1, 1}, []int64{25, 15, 30})) {
		t.Fatal("a zone that changed once but ended wrong was accepted")
	}
	if Correct(zones([]int{1, 0, 1}, []int64{25, 15, 35})) {
		t.Fatal("a zone with no change that moved was accepted")
	}
}

func TestCorrectAcceptsOnceManyTimesAndNever(t *testing.T) {
	if !Correct(zones([]int{1, 3, 0}, []int64{25, 15, 30})) {
		t.Fatal("once, three times with the same value, and never were all fine")
	}
}

func TestProgressCountsAnsweredZones(t *testing.T) {
	o := zones([]int{1, 1, 1}, []int64{25, 15, 35})
	o.Zones[0].Acked, o.Zones[2].Acked = true, true
	if progress(o) != 2 || progress(Outcome{}) != 0 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := (pattern{}).Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "r01" || cs[39].ID != "r40" || cs[0].Seed != firstSeed || cs[39].Seed != firstSeed+39 {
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

func TestEveryFaultCaseCarriesAFault(t *testing.T) {
	forced := 0
	for seed := uint64(1); seed <= 400; seed++ {
		fs := caseFaults(compare.Case{Params: drawParams(seed, true)})
		if len(fs) == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		if len(fs) == 1 && fs[0].A == "zone-1" {
			forced++
		}
	}
	if forced == 0 {
		t.Error("no seed exercised the forced zone-1 path or a lone zone-1 fault")
	}
	if len(caseFaults(compare.Case{Params: drawParams(1, false)})) != 0 {
		t.Error("a no-fault draw carried a fault")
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

func TestSetRequestsAreCorrectEverywhereAddRequestsAreNot(t *testing.T) {
	r, err := compare.Results((pattern{}).Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the set arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct >= wo.Fault.Cases {
		t.Error("the add arm never failed under loss, so the comparison teaches nothing")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != wo.All.Acked {
		t.Errorf("the arms completed %d and %d answers; the set arm should not "+
			"pass by doing less", w.All.Acked, wo.All.Acked)
	}
}
