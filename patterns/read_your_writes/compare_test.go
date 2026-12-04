package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsAnOlderVersionThanTheAcknowledgedOne(t *testing.T) {
	stale := Outcome{WriteAcked: true, WrittenVersion: 2, ReadDone: true, Version: 1}
	if Correct(stale) {
		t.Fatal("a read older than the acknowledged change was accepted")
	}
}

func TestCorrectAcceptsFreshNewerAndNotApplicable(t *testing.T) {
	ok := []struct {
		name string
		o    Outcome
	}{
		{"fresh", Outcome{WriteAcked: true, WrittenVersion: 2, ReadDone: true, Version: 2}},
		{"newer", Outcome{WriteAcked: true, WrittenVersion: 2, ReadDone: true, Version: 3}},
		{"change not acked", Outcome{ReadDone: true, Version: 1}},
		{"read not complete", Outcome{WriteAcked: true, WrittenVersion: 2}},
		{"neither", Outcome{}},
	}
	for _, tc := range ok {
		if !Correct(tc.o) {
			t.Errorf("%s was rejected", tc.name)
		}
	}
}

func TestProgressCountsFinishedOperations(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{WriteAcked: true}) != 1 || progress(Outcome{WriteAcked: true, ReadDone: true}) != 2 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "y01" || cs[39].ID != "y40" || cs[0].Seed != 2001 || cs[39].Seed != 2040 {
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
		l2, _ := c.Param(paramLagR2)
		l3, _ := c.Param(paramLagR3)
		if l2 != 0 && l3 == 0 {
			forced++
		}
	}
	if forced == 0 {
		t.Error("no seed exercised the single-lag path")
	}
}

func TestDrawnValuesStayInRange(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		target, _ := c.Param(paramRead)
		gap, _ := c.Param(paramGap)
		if target < 1 || target > 3 || gap < gapLoMs || gap > gapHiMs {
			t.Fatalf("seed %d: target %d gap %d", seed, target, gap)
		}
		for _, name := range []string{paramLagR2, paramLagR3} {
			if ms, _ := c.Param(name); ms != 0 && (ms < lagLoMs || ms > lagHiMs) {
				t.Fatalf("seed %d: %s = %d", seed, name, ms)
			}
		}
	}
}

func TestUnfinishedReadHasNoReadTime(t *testing.T) {
	w := sim.NewWorld(1, sim.Options{})
	if _, ok := readTime(w, Outcome{WriteAcked: true}, 40); ok {
		t.Fatal("an unfinished read has a time")
	}
	if ms, ok := readTime(w, Outcome{WriteAcked: true, ReadDone: true, Version: 2}, 40); ok || ms != 0 {
		t.Fatalf("a read with no mark has a time: %d %v", ms, ok)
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

func TestTheCheckIsCorrectInEveryCaseAndPlainReadsFailSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the checking arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("plain reads never failed, so the comparison teaches nothing")
	}
	if wo.Fault.Correct == 0 {
		t.Error("plain reads failed in every fault case: the cases are rigged")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("the checking arm finished %d of %d operations", w.All.Acked, w.All.Attempted)
	}
}

func TestTheCheckAddsMessagesOnlyWhenTheCopyIsBehind(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Arms.With.NoFault.Metrics[0].Max != r.Arms.Without.NoFault.Metrics[0].Max {
		t.Error("with nothing lagging, the check should add no messages")
	}
	if r.Arms.With.All.Metrics[0].Max <= r.Arms.Without.All.Metrics[0].Max {
		t.Error("the check never cost a message")
	}
}
