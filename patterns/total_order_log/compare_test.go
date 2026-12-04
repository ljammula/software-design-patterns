package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func state(price int, applied ...int) *WindowState {
	return &WindowState{Price: price, Applied: applied}
}

func TestCorrectRejectsDifferentPrices(t *testing.T) {
	bad := Outcome{Total: 2, Windows: []*WindowState{state(26, 1, 2), state(23, 2, 1), state(26, 1, 2)}}
	if Correct(bad) {
		t.Fatal("windows with different prices were accepted")
	}
}

func TestCorrectRejectsAWindowThatMissedAnUpdateEvenWithEqualPrices(t *testing.T) {
	bad := Outcome{Total: 2, Windows: []*WindowState{state(26, 1, 2), state(26, 1), state(26, 1, 2)}}
	if Correct(bad) {
		t.Fatal("a window with a missing update was accepted")
	}
	if Correct(Outcome{Total: 2}) {
		t.Fatal("an outcome with no windows was accepted")
	}
}

func TestCorrectAcceptsEqualPricesAfterEveryUpdate(t *testing.T) {
	ok := Outcome{Total: 2, Windows: []*WindowState{state(26, 1, 2), state(26, 1, 2), state(26, 1, 2)}}
	if !Correct(ok) {
		t.Fatal("agreeing windows were rejected")
	}
}

func TestProgressCountsWindowsThatApplyEverything(t *testing.T) {
	o := Outcome{Total: 2, Windows: []*WindowState{state(1, 1, 2), state(1, 1), state(1, 1, 2)}}
	if progress(o) != 2 {
		t.Fatalf("progress %d", progress(o))
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != caseCount || cs[0].ID != "t01" || cs[39].ID != "t40" || cs[0].Seed != firstSeed {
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

func TestEveryFaultCaseCarriesAFaultInRange(t *testing.T) {
	forced := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Seed: seed, Fault: true, Params: drawParams(seed, true)}
		fs := caseFaults(c)
		if len(fs) == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		if len(fs) == 1 {
			forced++
		}
		for k := 0; k < windows; k++ {
			if h := paramValue(c, lateWindowParam(k)); h != 0 && (h < lateLo || h > lateHi) {
				t.Fatalf("seed %d: window %d H=%d", seed, k+1, h)
			}
		}
	}
	if forced == 0 {
		t.Error("no seed had a single late window, so the forced path is unexercised")
	}
}

func TestUpdatesAlternateManagersAndKindsFollowTheParams(t *testing.T) {
	c := compare.Case{Params: []compare.Param{{Name: updateParam(0), Value: 4}, {Name: updateParam(1), Value: 0}}}
	us := caseUpdates(c)
	if len(us) != updatesPerCase || us[0].Kind != KindAdd || us[0].Arg != 4 || us[1].Kind != KindDouble ||
		us[0].Manager != "manager-a" || us[1].Manager != "manager-b" || us[5].At != 5*updateGapMs {
		t.Fatalf("updates %+v", us)
	}
}

func TestLastAppliedIsAbsentWhenAWindowIsShort(t *testing.T) {
	if _, ok := lastApplied(Outcome{Total: 2, Windows: []*WindowState{{Applied: []int{1, 2}, DoneAt: 9}, {Applied: []int{1}}}}); ok {
		t.Fatal("a short window has a finish time")
	}
	ms, ok := lastApplied(Outcome{Total: 1, Windows: []*WindowState{{Applied: []int{1}, DoneAt: 9}, {Applied: []int{1}, DoneAt: 14}}})
	if !ok || ms != 14 {
		t.Fatalf("%d, %v", ms, ok)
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

func TestSequencerArmAlwaysAgreesAndPlainArmDoesNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the sequencer arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct >= wo.Fault.Cases {
		t.Error("the plain arm never failed, so the comparison teaches nothing")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != w.All.Attempted || wo.All.Acked != wo.All.Attempted {
		t.Error("a window missed an update")
	}
	if w.All.Metrics[0].Median <= wo.All.Metrics[0].Median {
		t.Errorf("the sequencer's extra hop shows in no extra messages: %d against %d", w.All.Metrics[0].Median, wo.All.Metrics[0].Median)
	}
}

func TestSequencerArmAgreesOnSeedsOneToTwoHundred(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{ID: "p", Seed: seed, Fault: true, Params: drawParams(seed, true)}
		if arm := armFor(c, true, 0); !arm.Correct || arm.Err != "" {
			t.Fatalf("seed %d: %+v", seed, arm)
		}
	}
}
