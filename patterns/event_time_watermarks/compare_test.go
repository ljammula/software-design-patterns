package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func truth(counts ...int64) []int64 {
	out := make([]int64, maxWindows)
	copy(out, counts)
	return out
}

func TestCorrectAcceptsEveryWindowWithItsTrueCount(t *testing.T) {
	o := Outcome{True: truth(5, 0, 7), Emitted: []Emission{{0, 5, 100}, {2, 7, 300}}}
	if !Correct(o) {
		t.Fatal("a right outcome was rejected")
	}
	if !Correct(Outcome{True: truth()}) {
		t.Fatal("an outcome with no readings and no windows was rejected")
	}
}

func TestCorrectRejectsEachWayToBeWrong(t *testing.T) {
	tests := []struct {
		name string
		o    Outcome
	}{
		{"wrong count", Outcome{True: truth(5), Emitted: []Emission{{0, 4, 100}}}},
		{"window with no readings emitted", Outcome{True: truth(5), Emitted: []Emission{{0, 5, 100}, {1, 2, 200}}}},
		{"window with readings never emitted", Outcome{True: truth(5, 3), Emitted: []Emission{{0, 5, 100}}}},
		{"window emitted twice", Outcome{True: truth(5), Emitted: []Emission{{0, 5, 100}, {0, 5, 200}}}},
		{"window outside the range", Outcome{True: truth(5), Emitted: []Emission{{0, 5, 100}, {maxWindows, 1, 200}}}},
	}
	for _, tc := range tests {
		if Correct(tc.o) {
			t.Errorf("%s was accepted", tc.name)
		}
	}
}

func TestProgressCountsWindowsWithReadingsThatWereEmitted(t *testing.T) {
	acked, attempted := progress(Outcome{True: truth(5, 0, 3), Emitted: []Emission{{0, 5, 100}, {1, 1, 200}}})
	if acked != 1 || attempted != 2 {
		t.Fatalf("%d of %d", acked, attempted)
	}
}

func TestCasesAreStableAndEveryFaultCaseCarriesTheSlowLink(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "e01" || cs[39].ID != "e40" || cs[0].Seed != 5001 || cs[39].Seed != 5040 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		if c.Fault {
			faults++
			if len(caseFaults(c)) != 1 {
				t.Errorf("%s is a fault case without the slow link", c.ID)
			}
		} else if len(caseFaults(c)) != 0 {
			t.Errorf("%s is a no-fault case with a fault", c.ID)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestDrawnDelaysStayWithinTheAllowedLateness(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Seed: seed, Fault: true, Params: drawParams(seed, true)}
		hi, _ := c.Param(paramHi)
		lo, _ := c.Param(paramLo)
		hut, _ := c.Param(paramHut)
		if hi > allowedLateMs || lo < 150 || hi < lo || hut < 1 || hut > huts {
			t.Fatalf("seed %d drew %+v", seed, c.Params)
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

func TestEventTimeIsCorrectInEveryCaseAndArrivalFailsOnTheFaultCases(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the event-time arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("the arrival arm was wrong with no fault")
	}
	if wo.Fault.Correct >= wo.Fault.Cases {
		t.Error("the arrival arm never failed, so the comparison teaches nothing")
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("the event-time arm left windows unemitted: %d of %d", w.All.Acked, w.All.Attempted)
	}
}

func TestEventTimePaysInWaitingAndMemory(t *testing.T) {
	c := (pattern{}).Comparison().Cases[0]
	without, with := armFor(c, false, 0), armFor(c, true, 0)
	if with.Values[0] < allowedLateMs || without.Values[0] != 0 {
		t.Errorf("emit delay %d with, %d without", with.Values[0], without.Values[0])
	}
	if with.Values[1] <= without.Values[1] {
		t.Errorf("held %d with, %d without", with.Values[1], without.Values[1])
	}
}
