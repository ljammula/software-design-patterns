package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func caseWith(n, v int64) compare.Case {
	return compare.Case{ID: "x", Params: []compare.Param{{Name: paramNodes, Value: n}, {Name: paramVNodes, Value: v}}}
}

func armOf(moved, load int64) compare.Arm {
	return compare.Arm{Correct: true, Values: []int64{moved, load}}
}

func TestClaimHoldsWhenTheRingStaysWithinTheBound(t *testing.T) {
	cases := []compare.Case{caseWith(4, 16)}
	ok, _ := claim(cases)([]compare.Arm{armOf(8000, 1000)}, []compare.Arm{armOf(4000, 1200)}) // bound 2*10000/5 = 4000
	if !ok {
		t.Fatal("claim rejected a ring exactly at the bound")
	}
}

func TestClaimRejectsARingOverTheBound(t *testing.T) {
	cases := []compare.Case{caseWith(4, 16)}
	if ok, _ := claim(cases)([]compare.Arm{armOf(8000, 1000)}, []compare.Arm{armOf(4001, 1200)}); ok {
		t.Fatal("claim accepted a ring one key over 2K/(N+1)")
	}
}

func TestClaimRejectsModNMovingFewKeys(t *testing.T) {
	cases := []compare.Case{caseWith(4, 128)}
	if ok, _ := claim(cases)([]compare.Arm{armOf(4999, 1000)}, []compare.Arm{armOf(2000, 1100)}); ok {
		t.Fatal("claim accepted mod N moving under K/2 keys")
	}
}

func TestClaimRejectsASweepWithNoRingOfEnoughPoints(t *testing.T) {
	cases := []compare.Case{caseWith(4, 1)}
	if ok, _ := claim(cases)([]compare.Arm{armOf(8000, 1000)}, []compare.Arm{armOf(100, 1200)}); ok {
		t.Fatal("claim held with no case that has 16 or more points")
	}
}

func TestOnePointRingMayExceedTheBoundWithoutFailingTheClaim(t *testing.T) {
	cases := []compare.Case{caseWith(4, 16), caseWith(4, 1)}
	without := []compare.Arm{armOf(8000, 1000), armOf(8000, 1000)}
	with := []compare.Arm{armOf(2000, 1200), armOf(9000, 3000)}
	ok, statement := claim(cases)(without, with)
	if !ok {
		t.Fatalf("a losing one-point ring failed the claim: %s", statement)
	}
}

func TestCasesCoverTheSweepWithDistinctSeeds(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 36 {
		t.Fatalf("cases: %d", len(cs))
	}
	seen := map[uint64]bool{}
	for _, c := range cs {
		if c.Fault {
			t.Errorf("%s is a fault case; this comparison has no faults", c.ID)
		}
		if seen[c.Seed] {
			t.Errorf("seed %d repeats", c.Seed)
		}
		seen[c.Seed] = true
	}
	for _, name := range []string{paramNodes, paramVNodes} {
		values := map[int64]bool{}
		for _, c := range cs {
			v, _ := c.Param(name)
			values[v] = true
		}
		if len(values) < 3 {
			t.Errorf("%s sweeps %d values, want at least 3", name, len(values))
		}
	}
}

func TestReportShowsTheRingLosingOnBalanceAtOnePoint(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	with, without := r.Arms.With.All.Metrics[1], r.Arms.Without.All.Metrics[1]
	if with.Max <= without.Max {
		t.Fatalf("ring worst balance %d is no worse than mod N's %d: no loss to show", with.Max, without.Max)
	}
	if r.Arms.With.All.Metrics[0].Median >= r.Arms.Without.All.Metrics[0].Median {
		t.Fatal("the ring did not move fewer keys at the median")
	}
}

func TestReportSweepsServersAndPointsAndMarksTheBalanceLoss(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Params) != 2 || r.Params[0].Name != paramNodes || r.Params[1].Name != paramVNodes {
		t.Fatalf("params: %+v", r.Params)
	}
	for _, row := range r.Params[0].Rows {
		if row.Loses || row.With[0] >= row.Without[0] {
			t.Errorf("servers=%d: the ring should move fewer keys at the median: %+v", row.Value, row)
		}
	}
	for _, row := range r.Params[1].Rows {
		if !row.Loses {
			t.Errorf("points=%d: the ring's busiest server should be worse than mod N's at the median: %+v", row.Value, row)
		}
	}
}
