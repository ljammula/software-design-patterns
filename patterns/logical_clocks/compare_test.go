package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func eventsWith(stamps ...int64) Outcome {
	o := Outcome{}
	for i, s := range stamps {
		o.Events = append(o.Events, Event{Step: i, Stamp: s})
	}
	return o
}

func TestCorrectRejectsAnEffectStampedBeforeItsCause(t *testing.T) {
	if Correct(eventsWith(200, 111, 330, 400)) {
		t.Fatal("an event stamped before its cause was accepted")
	}
}

func TestCorrectRejectsAnInversionBetweenNonNeighbours(t *testing.T) {
	// each neighbour pair rises, but the last event is below the first
	if Correct(eventsWith(100, 150, 200, 90)) {
		t.Fatal("a stamp below an earlier cause two steps back was accepted")
	}
	if Correct(eventsWith(100, 300, 200, 400)) {
		t.Fatal("a stamp below a cause two steps back was accepted")
	}
}

func TestCorrectRejectsEqualStamps(t *testing.T) {
	if Correct(eventsWith(1, 2, 2, 4)) {
		t.Fatal("a cause and its effect with the same stamp were accepted")
	}
}

func TestCorrectAcceptsRisingStampsAndShortOutcomes(t *testing.T) {
	for _, o := range []Outcome{eventsWith(1, 2, 3, 4), eventsWith(200, 245), eventsWith(7), {}} {
		if !Correct(o) {
			t.Errorf("rejected %+v", o)
		}
	}
}

func TestProgressCountsRecordedEvents(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(eventsWith(1, 2)) != 2 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := (pattern{}).Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "c01" || cs[39].ID != "c40" || cs[0].Seed != firstSeed || cs[39].Seed != firstSeed+39 {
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

func TestEveryFaultCaseCarriesAFaultWithinTheStatedRange(t *testing.T) {
	forced := 0
	for seed := uint64(1); seed <= 400; seed++ {
		ps := drawParams(seed, true)
		fs := caseFaults(compare.Case{Params: ps})
		if len(fs) == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		if len(fs) == 1 && fs[0].A == "tower-2" {
			forced++
		}
		for _, p := range ps {
			if p.Value < -maxSkewMs || p.Value > maxSkewMs {
				t.Fatalf("seed %d: %s = %d is outside the stated range", seed, p.Name, p.Value)
			}
		}
	}
	if forced == 0 {
		t.Error("no seed exercised the tower-2 only path")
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

func TestLamportIsCorrectEverywhereOwnClocksAreNot(t *testing.T) {
	r, err := compare.Results((pattern{}).Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the Lamport arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct >= wo.Fault.Cases || wo.Fault.Correct == 0 {
		t.Errorf("own clocks were correct in %d of %d fault cases; the comparison "+
			"should show both outcomes", wo.Fault.Correct, wo.Fault.Cases)
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with true clocks")
	}
	if w.All.Acked != wo.All.Acked {
		t.Errorf("the arms recorded %d and %d events", w.All.Acked, wo.All.Acked)
	}
}
