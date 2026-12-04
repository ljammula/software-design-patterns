package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func armOf(reads, memory, empty int64) compare.Arm {
	return compare.Arm{Correct: true, Values: []int64{reads, memory, empty}}
}

func caseOf(bits int64) compare.Case {
	return compare.Case{ID: "c", Seed: 1, Params: []compare.Param{{Name: paramBits, Value: bits}, {Name: paramHits, Value: 0}}}
}

var claimCases = []compare.Case{caseOf(2), caseOf(8)}

func TestClaimHoldsWhenReadsFallAndFalsePositivesAreSmallFromEightBits(t *testing.T) {
	ok, statement := claim(claimCases)(
		[]compare.Arm{armOf(8000, 0, 999), armOf(8000, 0, 999)},
		[]compare.Arm{armOf(3000, 2048, 400), armOf(600, 8000, 50)})
	if !ok {
		t.Fatalf("claim rejected: %s", statement)
	}
}

func TestClaimRejectsACaseThatReadsTheSameOrMore(t *testing.T) {
	without := []compare.Arm{armOf(8000, 0, 999), armOf(8000, 0, 999)}
	if ok, _ := claim(claimCases)(without, []compare.Arm{armOf(8000, 2048, 400), armOf(600, 8000, 20)}); ok {
		t.Fatal("claim accepted a tie")
	}
	if ok, _ := claim(claimCases)(without, []compare.Arm{armOf(3000, 2048, 400), armOf(8001, 8000, 20)}); ok {
		t.Fatal("claim accepted a case that read more")
	}
}

func TestClaimRejectsTooManyFalsePositivesAtEightBits(t *testing.T) {
	without := []compare.Arm{armOf(8000, 0, 999), armOf(8000, 0, 999)}
	if ok, _ := claim(claimCases)(without, []compare.Arm{armOf(3000, 2048, 400), armOf(600, 8000, 51)}); ok {
		t.Fatal("claim accepted 51 per thousand at 8 bits")
	}
}

func TestClaimIgnoresFalsePositivesAtTwoBits(t *testing.T) {
	ok, _ := claim(claimCases)(
		[]compare.Arm{armOf(8000, 0, 999), armOf(8000, 0, 999)},
		[]compare.Arm{armOf(7000, 2048, 900), armOf(600, 8000, 20)})
	if !ok {
		t.Fatal("a high rate at 2 bits must not fail the claim")
	}
}

func TestClaimRejectsABaselineThatWastesLittle(t *testing.T) {
	if ok, _ := claim(claimCases)(
		[]compare.Arm{armOf(8000, 0, 999), armOf(8000, 0, 100)},
		[]compare.Arm{armOf(3000, 2048, 400), armOf(600, 8000, 20)}); ok {
		t.Fatal("claim accepted a baseline that wasted only 100 per thousand")
	}
}

func TestClaimRejectsNoCasesAndMismatchedArms(t *testing.T) {
	if ok, _ := claim(nil)(nil, nil); ok {
		t.Fatal("an empty comparison held")
	}
	if ok, _ := claim(claimCases)([]compare.Arm{armOf(8000, 0, 999)}, []compare.Arm{armOf(600, 8000, 20)}); ok {
		t.Fatal("arms that do not line up with the cases held")
	}
	if ok, _ := claim([]compare.Case{caseOf(2)})([]compare.Arm{armOf(8000, 0, 999)}, []compare.Arm{armOf(600, 8000, 20)}); ok {
		t.Fatal("a claim with no case at 8 bits or more held")
	}
}

func TestCasesCoverEveryCombinationWithDistinctSeeds(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if want := len(bitsSweep) * len(hitsSweep) * seedsPerPoint; len(cs) != want {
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

func TestReportClaimHoldsAndTheFilterLosesOnMemory(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	n := int64(len(pattern{}.Comparison().Cases))
	if r.Arms.With.All.Correct != n || r.Arms.Without.All.Correct != n {
		t.Fatal("an arm answered a lookup wrongly")
	}
	if len(r.Params) != 2 {
		t.Fatalf("params: %d", len(r.Params))
	}
	for _, p := range r.Params {
		for _, row := range p.Rows {
			if !row.Loses {
				t.Errorf("%s=%d: no loss shown, but the filters always cost memory", p.Name, row.Value)
			}
		}
	}
}

func TestAnInvalidConfigMakesTheArmAnError(t *testing.T) {
	c := compare.Case{ID: "x", Seed: 1, Params: []compare.Param{{Name: paramBits, Value: 0}, {Name: paramHits, Value: 0}}}
	if arm := runCase(c, true); arm.Err == "" {
		t.Fatal("a filter with no bits produced a result")
	}
}
