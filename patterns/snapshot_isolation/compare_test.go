package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsATotalNoCommitHeld(t *testing.T) {
	torn := Outcome{Counts: []Count{{North: 60, South: 60, Done: true}}, Pairs: []Pair{{60, 40}, {40, 60}}}
	if Correct(torn) {
		t.Fatal("a total of 120 was accepted when the shops only ever held 100")
	}
}

func TestCorrectRejectsAPairNoCommitHeldEvenWhenItsTotalMatchesAnother(t *testing.T) {
	// 60 + 50 = 110 = 55 + 55, but the shops never held 60 and 50 together.
	o := Outcome{Counts: []Count{{North: 60, South: 50, Done: true}}, Pairs: []Pair{{60, 40}, {55, 55}}}
	if Correct(o) {
		t.Fatal("a mixed pair was accepted because its total matched a commit's")
	}
}

func TestCorrectAcceptsAnyPairThatExistedAtSomeCommit(t *testing.T) {
	o := Outcome{Counts: []Count{{North: 70, South: 30, Done: true}, {North: 50, South: 55, Done: true}}, Pairs: []Pair{{70, 30}, {50, 55}}}
	if !Correct(o) {
		t.Fatal("pairs that existed were rejected")
	}
}

func TestCorrectRejectsACountThatNeverFinished(t *testing.T) {
	if Correct(Outcome{Counts: []Count{{North: 60, South: 40, Done: true}, {}}, Pairs: []Pair{{60, 40}}}) {
		t.Fatal("an unfinished count was accepted")
	}
}

func TestProgressCountsFinishedCounts(t *testing.T) {
	if progress(Outcome{Counts: []Count{{Done: true}, {}, {Done: true}}}) != 2 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "n01" || cs[39].ID != "n40" || cs[0].Seed != 7001 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		if c.Fault {
			faults++
		} else if len(caseFaults(c)) != 0 {
			t.Errorf("%s is a no-fault case with a fault", c.ID)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

// fourHopsMs is the longest a count can take on a normal link: two round trips of at most 10 ms a hop.
const fourHopsMs = 40

func TestEveryFaultCaseSlowsTheLinkAndNoFaultMovesWaitForTheCounts(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		f := compare.Case{Fault: true, Params: drawParams(seed, true)}
		if slow, _ := f.Param(paramSlow); slow < slowLoMs || slow > slowHiMs || len(caseFaults(f)) != 1 {
			t.Fatalf("seed %d: slow %d", seed, slow)
		}
		calm := casePlan(compare.Case{Params: drawParams(seed, false)})
		last := calm.CountAt[1]
		for _, m := range calm.Moves {
			if m.At <= last+fourHopsMs {
				t.Fatalf("seed %d: a no-fault move at %d overlaps a count ending near %d", seed, m.At, last)
			}
		}
	}
}

func TestMovesAlternateDirectionSoStockStaysPositive(t *testing.T) {
	plan := casePlan(pattern{}.Comparison().Cases[0])
	if len(plan.Moves) != 3 || plan.Moves[0].From != northShop || plan.Moves[1].From != southShop || plan.Moves[2].From != northShop {
		t.Fatalf("%+v", plan.Moves)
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

func TestSnapshotsAreAlwaysCorrectAndReadsOfTheLatestSometimesTear(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("snapshots tore a count in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases || wo.Fault.Correct == 0 {
		t.Errorf("latest-value reads correct in %d of %d fault cases: the comparison should show both outcomes", wo.Fault.Correct, wo.Fault.Cases)
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != w.All.Attempted || wo.All.Acked != wo.All.Attempted {
		t.Error("a count did not finish")
	}
}

func TestSnapshotsCostVersions(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	with, without := r.Arms.With.Fault.Metrics[0], r.Arms.Without.Fault.Metrics[0]
	if with.Max <= without.Max || without.Max != 2 {
		t.Errorf("peak versions: with up to %d, without up to %d", with.Max, without.Max)
	}
}
