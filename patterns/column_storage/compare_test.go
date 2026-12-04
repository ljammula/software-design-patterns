package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func armOf(agg, fetch, stored int64) compare.Arm {
	return compare.Arm{Correct: true, Values: []int64{agg, fetch, stored}}
}

func TestClaimHoldsWhenAggregateReadsLessAndFetchReadsMoreInEveryCase(t *testing.T) {
	ok, statement := claim(
		[]compare.Arm{armOf(1000, 100, 500), armOf(900, 100, 500)},
		[]compare.Arm{armOf(200, 400, 400), armOf(899, 101, 600)})
	if !ok {
		t.Fatalf("claim rejected: %s", statement)
	}
}

func TestClaimRejectsAnAggregateThatReadsTheSameOrMore(t *testing.T) {
	without := []compare.Arm{armOf(1000, 100, 500), armOf(900, 100, 500)}
	if ok, _ := claim(without, []compare.Arm{armOf(200, 400, 400), armOf(900, 400, 400)}); ok {
		t.Fatal("claim accepted a tie on the aggregate")
	}
	if ok, _ := claim(without, []compare.Arm{armOf(200, 400, 400), armOf(901, 400, 400)}); ok {
		t.Fatal("claim accepted an aggregate that read more")
	}
}

func TestClaimRejectsAFetchThatReadsTheSameOrLess(t *testing.T) {
	without := []compare.Arm{armOf(1000, 100, 500), armOf(900, 100, 500)}
	if ok, _ := claim(without, []compare.Arm{armOf(200, 400, 400), armOf(200, 100, 400)}); ok {
		t.Fatal("claim accepted a tie on the fetch")
	}
	if ok, _ := claim(without, []compare.Arm{armOf(200, 400, 400), armOf(200, 99, 400)}); ok {
		t.Fatal("claim accepted a fetch that read less")
	}
}

func TestClaimDoesNotRequireFewerBytesStored(t *testing.T) {
	ok, statement := claim([]compare.Arm{armOf(1000, 100, 500)}, []compare.Arm{armOf(200, 400, 9000)})
	if !ok || statement == "" {
		t.Fatalf("bytes stored must not decide the claim: %v %q", ok, statement)
	}
}

func TestClaimRejectsNoCases(t *testing.T) {
	if ok, _ := claim(nil, nil); ok {
		t.Fatal("an empty comparison held")
	}
}

func TestCasesCoverEveryCombinationWithDistinctSeeds(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if want := len(colsSweep) * len(shareSweep) * seedsPerPoint; len(cs) != want {
		t.Fatalf("cases: %d, want %d", len(cs), want)
	}
	seeds, ids := map[uint64]bool{}, map[string]bool{}
	for _, c := range cs {
		if c.Fault || seeds[c.Seed] || ids[c.ID] {
			t.Errorf("%s: fault, or a repeated seed or id", c.ID)
		}
		seeds[c.Seed], ids[c.ID] = true, true
	}
}

func TestReportClaimHoldsAndColumnsLoseOnWholeRows(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	n := int64(len(pattern{}.Comparison().Cases))
	if r.Arms.With.All.Correct != n || r.Arms.Without.All.Correct != n {
		t.Fatal("an arm answered a query wrongly")
	}
	if len(r.Params) != 2 {
		t.Fatalf("params: %d", len(r.Params))
	}
	for _, p := range r.Params {
		for _, row := range p.Rows {
			if !row.Loses {
				t.Errorf("%s=%d: no loss shown, but whole-row fetches always read more", p.Name, row.Value)
			}
		}
	}
}

func TestAnInvalidCaseMakesTheArmAnError(t *testing.T) {
	c := compare.Case{ID: "x", Seed: 1, Params: []compare.Param{{Name: paramCols, Value: 0}, {Name: paramShare, Value: 100}}}
	if arm := runCase(c, true); arm.Err == "" {
		t.Fatal("a table with no columns produced a result")
	}
}
