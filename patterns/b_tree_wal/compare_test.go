package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsEachKindOfDamage(t *testing.T) {
	good := Outcome{Audited: true, Acked: []int64{1, 2}, Found: 2}
	if !Correct(good) {
		t.Fatal("a clean outcome was rejected")
	}
	bad := []struct {
		name string
		o    Outcome
	}{
		{"lost key", Outcome{Audited: true, Acked: []int64{1, 2}, Found: 1}},
		{"orphan page", Outcome{Audited: true, Acked: []int64{1, 2}, Found: 2, Orphans: 1}},
		{"damaged page", Outcome{Audited: true, Acked: []int64{1, 2}, Found: 2, Damaged: 1}},
		{"audit never ran", Outcome{Acked: []int64{1, 2}, Found: 2}},
		{"no keys, no audit", Outcome{}},
	}
	for _, tc := range bad {
		if Correct(tc.o) {
			t.Errorf("%s was accepted", tc.name)
		}
	}
}

func TestCorrectAcceptsAnEmptyAuditedTree(t *testing.T) {
	if !Correct(Outcome{Audited: true}) {
		t.Fatal("a crash before any acknowledgement left nothing to lose, but was rejected")
	}
}

func TestProgressCountsAcknowledgedKeys(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{Acked: []int64{4, 5, 6}}) != 3 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "w01" || cs[39].ID != "w40" || cs[0].Seed != 4001 || cs[39].Seed != 4040 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults, torn := 0, 0
	for _, c := range cs {
		if c.Fault {
			faults++
			torn += int(boolInt(isTorn(c)))
		} else if len(caseCrashes(c)) != 0 || isTorn(c) {
			t.Errorf("%s is a no-fault case with faults", c.ID)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
	if torn < 8 || torn > 22 {
		t.Fatalf("%d of 30 fault cases tear a page, want about half", torn)
	}
}

func TestEveryFaultCaseCrashesInRangeAndSomeCrashTwice(t *testing.T) {
	twice := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Fault: true, Params: drawParams(seed, true)}
		crashes := caseCrashes(c)
		if len(crashes) == 0 || crashes[0] < 0 || crashes[0] >= firstCrashMax {
			t.Fatalf("seed %d: crashes %v", seed, crashes)
		}
		if len(crashes) == 2 {
			twice++
			if crashes[1] <= crashes[0] || crashes[1]-crashes[0] > secondCrashMaxGap {
				t.Fatalf("seed %d: second crash %v", seed, crashes)
			}
		}
	}
	if twice < 70 || twice > 130 {
		t.Fatalf("%d of 200 fault cases crash twice, want about 100", twice)
	}
}

func TestTheFirstDrawnCrashFiresOnBothArmsAndAllFireOnTheLogArm(t *testing.T) {
	for _, c := range (pattern{}).Comparison().Cases {
		for _, with := range []bool{false, true} {
			w, _ := runWorld(c, with)
			crashes := 0
			for _, e := range w.Log.Events() {
				if e.Kind == sim.KindCrash {
					crashes++
				}
			}
			drawn := len(caseCrashes(c))
			// an in-place arm whose tree was damaged stops writing, so a later crash may never come
			if crashes > drawn || (drawn > 0 && crashes == 0) || (with && crashes != drawn) {
				t.Errorf("%s with=%v: %d crashes fired, %d drawn", c.ID, with, crashes, drawn)
			}
		}
	}
}

// runWorld runs a case and returns its world and outcome.
func runWorld(c compare.Case, with bool) (*sim.World, Outcome) {
	var faults []sim.Fault
	for _, n := range caseCrashes(c) {
		faults = append(faults, sim.CrashAfter(dbNode, n))
	}
	w := sim.NewWorld(c.Seed, sim.Options{Faults: faults, TornPages: isTorn(c)})
	out := Run(w, w, w.Log, w.Disk(dbNode), w.Metrics, w.Disk(dbNode), Config{Log: with, Keys: Keys(w.Stream("workload"), keysPerCase)})
	w.Run(runUntilMs)
	return w, *out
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

func TestLogIsCorrectInEveryCaseAndInPlaceWritesAreNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the log arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct >= wo.Fault.Cases {
		t.Error("the in-place arm never failed, so the crashes are not reaching it")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.NoFault.Metrics[0].Median <= wo.NoFault.Metrics[0].Median {
		t.Error("the log arm shows no extra bytes written when nothing fails")
	}
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func TestAnAuditThatDidNotRunIsAnErrorArmNotAViolation(t *testing.T) {
	w := sim.NewWorld(1, sim.Options{})
	arm := armOf(Outcome{Acked: []int64{1}}, w) // Audited is false
	if arm.Err == "" {
		t.Fatalf("an unaudited run was scored: %+v", arm)
	}
	if ok := armOf(Outcome{Audited: true}, w); ok.Err != "" {
		t.Fatalf("an audited run errored: %q", ok.Err)
	}
}

func TestACrashScheduledPastTheLastOperationDoesNotChangeTheVerdict(t *testing.T) {
	for _, with := range []bool{false, true} {
		for _, c := range (pattern{}).Comparison().Cases[:30] {
			if v, _ := c.Param(paramSecondOp); v != 0 {
				continue // only a case with no second crash can take one past the end
			}
			base := armFor(c, with, 0)
			late := c
			late.Params = append(slices.Clone(c.Params), compare.Param{Name: paramSecondOp, Value: 100000})
			late.Params = slices.DeleteFunc(late.Params, func(p compare.Param) bool { return p.Name == paramSecondOp && p.Value == 0 })
			got := armFor(late, with, 0)
			if got.Correct != base.Correct || got.Acked != base.Acked || got.Err != "" {
				t.Fatalf("%s with=%v: verdict changed by a late crash: %+v vs %+v", c.ID, with, got, base)
			}
		}
	}
}
