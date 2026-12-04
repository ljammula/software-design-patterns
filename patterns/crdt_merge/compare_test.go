package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectNeedsEveryPointToReportTheTotal(t *testing.T) {
	bad := []Outcome{
		{HandedIn: 14, Reports: [3]int64{5, 5, 5}, Settled: true},
		{HandedIn: 14, Reports: [3]int64{14, 14, 13}, Settled: true},
		{HandedIn: 14, Reports: [3]int64{14, 15, 14}, Settled: true}, // a tin counted twice is also wrong
		{HandedIn: 14, Reports: [3]int64{14, 14, 14}},                // never reported
	}
	for i, o := range bad {
		if Correct(o) {
			t.Errorf("case %d was accepted", i)
		}
	}
	if !Correct(Outcome{HandedIn: 14, Reports: [3]int64{14, 14, 14}, Settled: true}) {
		t.Error("a correct outcome was rejected")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "c01" || cs[39].ID != "c40" || cs[0].Seed != 5001 || cs[39].Seed != 5040 {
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

func TestBatchesAreDrawnFromTheSeedAndSpacedApart(t *testing.T) {
	a, b := batchesFor(7), batchesFor(7)
	if len(a) != batches {
		t.Fatalf("%d batches", len(a))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatal("batches differ between draws of one seed")
		}
		if a[i].Tins < minTins || a[i].Tins > maxTins || a[i].Point < 0 || a[i].Point >= len(points) {
			t.Fatalf("batch %d out of range: %+v", i, a[i])
		}
		if i > 0 && a[i].At-a[i-1].At != batchGapMs {
			t.Fatalf("batch %d is %d ms after the one before", i, a[i].At-a[i-1].At)
		}
	}
}

func TestEveryFaultCaseCarriesAFaultAndEachKindIsDrawnAlone(t *testing.T) {
	cutOnly, slowOnly := 0, 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		if len(caseFaults(c)) == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		cutP, _ := c.Param(paramCutPoint)
		slow, _ := c.Param(paramSlowLink)
		if cutP != 0 && slow == 0 {
			cutOnly++
		}
		if cutP == 0 && slow != 0 {
			slowOnly++
		}
	}
	if cutOnly == 0 || slowOnly == 0 {
		t.Errorf("cut-only %d, slow-only %d", cutOnly, slowOnly)
	}
}

func TestACutIsolatesOnePointFromBothOthers(t *testing.T) {
	c := compare.Case{Params: []compare.Param{
		{Name: paramCutPoint, Value: 2}, {Name: paramCutAt, Value: 200}, {Name: paramCutFor, Value: 100},
		{Name: paramSlowLink, Value: 3}, {Name: paramSlowMs, Value: 150},
	}}
	fs := caseFaults(c)
	if len(fs) != 3 {
		t.Fatalf("%d faults, want two cuts and one slow link", len(fs))
	}
	if fs[0].A != "r2" || fs[0].B != "r1" || fs[1].A != "r2" || fs[1].B != "r3" || fs[0].T0 != 200 || fs[0].T1 != 300 {
		t.Fatalf("cuts %+v %+v", fs[0], fs[1])
	}
	if fs[2].A != "r3" || fs[2].B != "r1" || fs[2].Lo != 150 {
		t.Fatalf("slow link %+v", fs[2])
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

func TestCountsPerPointAreCorrectInEveryCaseAndOneNumberFailsSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("counts per point lost tins in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("one number never lost tins, so the comparison teaches nothing")
	}
	if wo.Fault.Correct == 0 {
		t.Error("one number lost tins in every fault case: the cases are rigged")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != w.All.Attempted || w.All.Attempted != 40*batches {
		t.Errorf("acked %d of %d", w.All.Acked, w.All.Attempted)
	}
	if w.All.Metrics[1].Min <= wo.All.Metrics[1].Min {
		t.Error("a count per point cost no extra bytes")
	}
}
