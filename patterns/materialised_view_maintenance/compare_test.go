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

func TestEverySweptValueTakesAtLeastThreeValuesAndHasTwoSeeds(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != len(ratioSweep)*len(rowsSweep)*seedsPerPoint || len(cs) > 60 {
		t.Fatalf("cases: %d", len(cs))
	}
	for _, c := range cs {
		if c.Fault {
			t.Errorf("%s is a fault case: this comparison has none", c.ID)
		}
	}
	if len(ratioSweep) < 3 || len(rowsSweep) < 3 {
		t.Fatal("a sweep has fewer than three values")
	}
}

func armOf(values ...int64) compare.Arm { return compare.Arm{Values: values} }

func TestClaimNeedsTheViewToWinWhenBoardsAreCommonAndLoseWhenTheyAreRare(t *testing.T) {
	cases := []compare.Case{
		{ID: "a", Params: []compare.Param{{Name: paramRatio, Value: 20}, {Name: paramRows, Value: 64}}},
		{ID: "b", Params: []compare.Param{{Name: paramRatio, Value: 2}, {Name: paramRows, Value: 64}}},
	}
	good := func(winView, loseView int64) (bool, string) {
		without := []compare.Arm{armOf(0, 0, 500), armOf(0, 0, 200)}
		with := []compare.Arm{armOf(0, 0, winView), armOf(0, 0, loseView)}
		return claim(cases)(without, with)
	}
	if ok, _ := good(400, 300); !ok {
		t.Fatal("the stated bound was rejected")
	}
	if ok, _ := good(500, 300); ok {
		t.Error("a tie where the view should win was accepted")
	}
	if ok, _ := good(400, 200); ok {
		t.Error("a tie where the view should lose was accepted")
	}
	if ok, _ := good(600, 300); ok {
		t.Error("a loss where the view should win was accepted")
	}
	if ok, _ := good(400, 100); ok {
		t.Error("a win where the view should lose was accepted")
	}
	if ok, _ := claim(nil)(nil, nil); ok {
		t.Error("an empty comparison satisfied the claim")
	}
}

func TestACaseRunsToCompletion(t *testing.T) {
	c := pattern{}.Comparison().Cases[0]
	if free := armFor(c, true, 0); free.Err != "" || free.Acked != free.Attempted {
		t.Fatalf("%+v", free)
	}
}

func TestTheViewIsRightInEveryCaseAndLosesAtTheLowestRatio(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Arms.With.All.Correct != r.Arms.With.All.Cases || r.Arms.Without.All.Correct != r.Arms.Without.All.Cases {
		t.Error("an arm showed a wrong total")
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim %+v", r.Claim)
	}
	loses := 0
	for _, p := range r.Params {
		for _, row := range p.Rows {
			if row.Loses {
				loses++
			}
		}
	}
	if loses == 0 {
		t.Error("no swept value shows the view losing")
	}
	var ratio compare.ParamReport
	for _, p := range r.Params {
		if p.Name == paramRatio {
			ratio = p
		}
	}
	if len(ratio.Rows) != 3 || !ratio.Rows[0].Loses || ratio.Rows[2].Loses {
		t.Errorf("ratio rows %+v", ratio.Rows)
	}
}

func TestEverySeedFromOneToTwoHundredShowsRightTotalsInBothArms(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{ID: "x", Seed: seed, Params: []compare.Param{{Name: paramRatio, Value: 20}, {Name: paramRows, Value: 64}}}
		for _, with := range []bool{false, true} {
			if a := armFor(c, with, 0); !a.Correct || a.Err != "" {
				t.Fatalf("seed %d with=%v: %+v", seed, with, a)
			}
		}
	}
}
