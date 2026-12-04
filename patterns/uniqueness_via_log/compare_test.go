package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestComparisonIsAValidSpec(t *testing.T) {
	if err := compare.Validate(pattern{}.Comparison()); err != nil {
		t.Fatal(err)
	}
}

func TestCorrectRejectsABibGrantedTwice(t *testing.T) {
	twice := Outcome{Answers: []Answer{{Runner: 0, Bib: 1, Granted: true}, {Runner: 1, Bib: 1, Granted: true}}}
	if Correct(twice) {
		t.Fatal("a bib granted to two runners was accepted")
	}
	once := Outcome{Answers: []Answer{{Runner: 0, Bib: 1, Granted: true}, {Runner: 1, Bib: 1, Granted: false}, {Runner: 2, Bib: 2, Granted: true}}}
	if !Correct(once) {
		t.Fatal("one grant per bib was rejected")
	}
	if !Correct(Outcome{}) {
		t.Fatal("no answers cannot break uniqueness")
	}
}

func TestProgressCountsBibsHeldOutOfBibsAsked(t *testing.T) {
	cfg := Config{Claims: []Claim{{Bib: 1}, {Bib: 1}, {Bib: 2}, {Bib: 3}}}
	if got := bibsAsked(cfg); got != 3 {
		t.Fatalf("asked %d", got)
	}
	o := Outcome{Answers: []Answer{{Bib: 1, Granted: true}, {Bib: 1, Granted: true}, {Bib: 2, Granted: false}}}
	if got := bibsHeld(o); got != 1 {
		t.Fatalf("held %d: a bib granted twice, or refused, counts at most once", got)
	}
}

func TestCasesAreStableAndOnlyFaultCasesHaveALag(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "u01" || cs[39].ID != "u40" || cs[0].Seed != firstSeed {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		n := len(caseOptions(c).Faults)
		if c.Fault {
			faults++
			if n != 1 {
				t.Errorf("%s is a fault case with %d faults", c.ID, n)
			}
		} else if n != 0 || param(c, paramAt(2)) != quietGapMs {
			t.Errorf("%s is a no-fault case with %d faults, second claim at %d", c.ID, n, param(c, paramAt(2)))
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestDrawnClaimsStayInTheStatedRanges(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		if lag := param(c, paramLag); lag < lagLo || lag > lagHi {
			t.Fatalf("seed %d: lag %d", seed, lag)
		}
		for i := 1; i <= claimCount; i++ {
			if at, bib := param(c, paramAt(i)), param(c, paramBib(i)); at < 0 || at > burstMs || bib < 1 || bib > bibCount {
				t.Fatalf("seed %d: claim %d at %d for bib %d", seed, i, at, bib)
			}
		}
	}
}

func TestEventCapMakesTheArmAnError(t *testing.T) {
	c := pattern{}.Comparison().Cases[0]
	capped := armFor(c, true, 5)
	if capped.Err == "" || capped.Events != 5 {
		t.Fatalf("%+v", capped)
	}
	if free := armFor(c, true, 0); free.Err != "" || free.Events <= 5 {
		t.Fatalf("%+v", free)
	}
}

func TestTheLogGrantsEachBibOnceInEveryCaseAndTheCheckThenClaimDoesNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the log arm granted a bib twice in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases || wo.Fault.Correct == 0 {
		t.Errorf("the check-then-claim arm was right in %d of %d fault cases: need both", wo.Fault.Correct, wo.Fault.Cases)
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm granted a bib twice with no overlap")
	}
	if w.All.Acked != w.All.Attempted || wo.All.Acked != wo.All.Attempted {
		t.Errorf("an arm left a bib unheld: with %d of %d, without %d of %d", w.All.Acked, w.All.Attempted, wo.All.Acked, wo.All.Attempted)
	}
}

func TestEverySeedFromOneToTwoHundredGrantsEachBibOnceWithTheLog(t *testing.T) {
	failed := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{ID: "x", Seed: seed, Fault: true, Params: drawParams(seed, true)}
		if a := armFor(c, true, 0); !a.Correct || a.Err != "" || a.Acked != a.Attempted {
			failed++
		}
	}
	if failed != 0 {
		t.Fatalf("the log arm failed in %d of 200 seeds", failed)
	}
}
