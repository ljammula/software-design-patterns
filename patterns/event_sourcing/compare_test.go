package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectComparesTheLevelWithTheFixedFold(t *testing.T) {
	moves := []int64{-150, 120}
	good := Outcome{ReadDone: true, Level: Fold(BugNone, moves), Delivered: moves}
	bad := Outcome{ReadDone: true, Level: 999, Delivered: moves}
	unread := Outcome{Level: good.Level, Delivered: moves}
	if !Correct(good) || Correct(bad) || Correct(unread) {
		t.Fatal("Correct misjudged an outcome")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "e01" || cs[39].ID != "e40" || cs[0].Seed != 1001 || cs[39].Seed != 1040 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		bug, _ := c.Param(paramBug)
		if c.Fault {
			faults++
			if bug == int64(BugNone) {
				t.Errorf("%s is a fault case without a bug", c.ID)
			}
		} else if bug != int64(BugNone) {
			t.Errorf("%s is a no-fault case with a bug", c.ID)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestBothBugKindsAndEveryFixPointAppear(t *testing.T) {
	kinds, fixes := map[int64]bool{}, map[int64]bool{}
	for seed := uint64(1); seed <= 200; seed++ {
		for _, p := range drawParams(seed, true) {
			if p.Name == paramBug {
				kinds[p.Value] = true
			} else {
				fixes[p.Value] = true
			}
		}
	}
	if len(kinds) != 2 || len(fixes) != maxFixAfter-minFixAfter+1 {
		t.Fatalf("kinds %v, fixes %v", kinds, fixes)
	}
}

func TestMovesAreStableInRange(t *testing.T) {
	a, b := drawMoves(5), drawMoves(5)
	if len(a) != moveCount {
		t.Fatalf("%d moves", len(a))
	}
	for i, m := range a {
		if m != b[i] || m == 0 || m > maxLitres || m < -maxLitres || (m > -minLitres && m < minLitres) {
			t.Fatalf("move %d is %d", i, m)
		}
	}
}

func TestEventCapMakesTheArmAnError(t *testing.T) {
	c := (pattern{}).Comparison().Cases[0]
	if capped := armFor(c, true, 5); capped.Err == "" || capped.Events != 5 {
		t.Fatalf("%+v", capped)
	}
	if free := armFor(c, true, 0); free.Err != "" || free.Events <= 5 {
		t.Fatalf("%+v", free)
	}
}

func TestEventLogIsCorrectInEveryCaseAndInPlaceIsNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the event log broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct >= wo.Fault.Cases {
		t.Error("the in-place arm never failed")
	}
	if wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("the in-place arm was wrong with no bug")
	}
	if w.All.Metrics[1].Median <= wo.All.Metrics[1].Median {
		t.Error("the log should cost more records")
	}
}
