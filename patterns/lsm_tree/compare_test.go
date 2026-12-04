package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func armOf(written, reads int64) compare.Arm {
	return compare.Arm{Correct: true, Values: []int64{written, reads}}
}

func TestClaimHoldsWhenEveryCaseWritesLess(t *testing.T) {
	ok, statement := claim([]compare.Arm{armOf(1000, 1000), armOf(900, 1000)}, []compare.Arm{armOf(100, 3000), armOf(899, 1000)})
	if !ok {
		t.Fatalf("claim rejected: %s", statement)
	}
}

func TestClaimRejectsOneCaseThatWritesTheSameOrMore(t *testing.T) {
	without := []compare.Arm{armOf(1000, 1000), armOf(900, 1000)}
	if ok, _ := claim(without, []compare.Arm{armOf(100, 1000), armOf(900, 1000)}); ok {
		t.Fatal("claim accepted a tie")
	}
	if ok, _ := claim(without, []compare.Arm{armOf(100, 1000), armOf(901, 1000)}); ok {
		t.Fatal("claim accepted a case that wrote more")
	}
}

func TestClaimRejectsNoCases(t *testing.T) {
	if ok, _ := claim(nil, nil); ok {
		t.Fatal("an empty comparison held")
	}
}

func TestClaimDoesNotRequireFewerReads(t *testing.T) {
	ok, statement := claim([]compare.Arm{armOf(1000, 1000)}, []compare.Arm{armOf(10, 5000)})
	if !ok || statement == "" {
		t.Fatalf("reads must not decide the claim: %v %q", ok, statement)
	}
}

func TestCasesCoverEveryCombinationWithDistinctSeeds(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 27 {
		t.Fatalf("cases: %d", len(cs))
	}
	seeds, combos := map[uint64]bool{}, map[string]bool{}
	for _, c := range cs {
		if c.Fault || seeds[c.Seed] {
			t.Errorf("%s: fault or repeated seed", c.ID)
		}
		seeds[c.Seed], combos[c.ID] = true, true
	}
	if len(combos) != 27 {
		t.Fatalf("distinct combinations: %d", len(combos))
	}
}

func TestReportClaimHoldsAndTheTreeLosesOnReads(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	if r.Arms.With.All.Correct != 27 || r.Arms.Without.All.Correct != 27 {
		t.Fatal("an arm returned a wrong lookup")
	}
	if r.Arms.With.All.Metrics[0].Median*10 >= r.Arms.Without.All.Metrics[0].Median {
		t.Error("the LSM median is not ten times lower")
	}
	if len(r.Params) != 3 {
		t.Fatalf("params: %d", len(r.Params))
	}
	for _, p := range r.Params {
		for _, row := range p.Rows {
			if !row.Loses {
				t.Errorf("%s=%d: no loss shown, but the LSM tree reads more pages at every point", p.Name, row.Value)
			}
		}
	}
}

func TestAnInvalidConfigMakesTheArmAnError(t *testing.T) {
	c := compare.Case{ID: "x", Seed: 1, Params: []compare.Param{{Name: paramPageKB, Value: 0}, {Name: paramMemtable, Value: 64}, {Name: paramValue, Value: 32}}}
	if arm := runCase(c, true); arm.Err == "" {
		t.Fatal("a zero-byte page produced a result")
	}
}
