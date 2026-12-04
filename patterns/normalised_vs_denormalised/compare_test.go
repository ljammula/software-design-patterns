package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func caseOf(views int64) compare.Case {
	return compare.Case{ID: "x", Params: []compare.Param{{Name: paramViews, Value: views}}}
}

func armOps(total int64) compare.Arm { return compare.Arm{Correct: true, Values: []int64{0, 0, total}} }

func TestClaimHoldsWhenTheCopyWinsAtManyViewsAndLosesAtFew(t *testing.T) {
	cases := []compare.Case{caseOf(10), caseOf(1000)}
	ok, _ := claim(cases)([]compare.Arm{armOps(70), armOps(7000)}, []compare.Arm{armOps(140), armOps(4100)})
	if !ok {
		t.Fatal("claim rejected the expected outcome")
	}
}

func TestClaimRejectsACopyThatIsNotCheaperAtManyViews(t *testing.T) {
	cases := []compare.Case{caseOf(10), caseOf(1000)}
	if ok, _ := claim(cases)([]compare.Arm{armOps(70), armOps(7000)}, []compare.Arm{armOps(140), armOps(7000)}); ok {
		t.Fatal("claim accepted a tie at 1000 views")
	}
}

func TestClaimRejectsACopyThatIsAlsoCheaperAtFewViews(t *testing.T) {
	cases := []compare.Case{caseOf(10), caseOf(1000)}
	if ok, _ := claim(cases)([]compare.Arm{armOps(70), armOps(7000)}, []compare.Arm{armOps(70), armOps(4100)}); ok {
		t.Fatal("claim accepted a copy that does not lose at 10 views")
	}
}

func TestClaimNeedsBothKindsOfCase(t *testing.T) {
	if ok, _ := claim([]compare.Case{caseOf(1000)})([]compare.Arm{armOps(7000)}, []compare.Arm{armOps(4100)}); ok {
		t.Fatal("claim held with no 10-view case")
	}
	if ok, _ := claim([]compare.Case{caseOf(10)})([]compare.Arm{armOps(70)}, []compare.Arm{armOps(140)}); ok {
		t.Fatal("claim held with no 1000-view case")
	}
}

func TestCasesCoverTheSweepWithDistinctSeedsAndNoFaults(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 9 {
		t.Fatalf("cases: %d", len(cs))
	}
	seeds, views := map[uint64]bool{}, map[int64]bool{}
	for _, c := range cs {
		if c.Fault || seeds[c.Seed] {
			t.Errorf("%s: fault %v or repeated seed", c.ID, c.Fault)
		}
		seeds[c.Seed] = true
		v, _ := c.Param(paramViews)
		views[v] = true
	}
	if len(views) != 3 {
		t.Fatalf("views per rename takes %d values, want 3", len(views))
	}
}

func TestReportShowsWhereTheCopyLoses(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	rows := r.Params[0].Rows
	if len(rows) != 3 || !rows[0].Loses || rows[1].Loses || rows[2].Loses {
		t.Fatalf("rows %+v: the copy should lose only at 10 views per rename", rows)
	}
	if r.Arms.With.All.Correct != r.Arms.With.All.Cases || r.Arms.Without.All.Correct != r.Arms.Without.All.Cases {
		t.Error("an arm showed a wrong name")
	}
	if with, without := r.Arms.With.All.Metrics[0].Median, r.Arms.Without.All.Metrics[0].Median; with >= without {
		t.Errorf("reads per 1000 views: with %d, without %d", with, without)
	}
	if with, without := r.Arms.With.All.Metrics[1].Median, r.Arms.Without.All.Metrics[1].Median; with <= without {
		t.Errorf("writes per rename: with %d, without %d", with, without)
	}
}

func TestAnErrorFromTheRunMakesTheArmAnError(t *testing.T) {
	// zero views is not a workload: the arm must report an error, not a number
	if arm := runCase(caseOf(0), true); arm.Err == "" {
		t.Fatal("zero views produced a result")
	}
}
