package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func armOf(reads, indexBytes int64) compare.Arm {
	return compare.Arm{Correct: true, Values: []int64{reads, indexBytes, 1, 1000}}
}

func caseOf(keys int64) compare.Case {
	return compare.Case{ID: "c", Seed: 1, Params: []compare.Param{{Name: paramKeys, Value: keys}}}
}

var claimCases = []compare.Case{caseOf(10), caseOf(8000)}

func TestClaimHoldsWhenOnePageAndTheBigLogReadsTenTimesMore(t *testing.T) {
	ok, statement := claim(claimCases)([]compare.Arm{armOf(1000, 0), armOf(10000, 0)}, []compare.Arm{armOf(1000, 240), armOf(1000, 192000)})
	if !ok {
		t.Fatalf("claim rejected: %s", statement)
	}
}

func TestClaimRejectsAnIndexedLookupThatReadsMoreThanOnePage(t *testing.T) {
	without := []compare.Arm{armOf(1000, 0), armOf(10000, 0)}
	if ok, _ := claim(claimCases)(without, []compare.Arm{armOf(1000, 240), armOf(1001, 192000)}); ok {
		t.Fatal("claim accepted a lookup that read more than one page")
	}
	if ok, _ := claim(claimCases)(without, []compare.Arm{armOf(999, 240), armOf(1000, 192000)}); ok {
		t.Fatal("claim accepted a count other than one page")
	}
}

func TestClaimRejectsABareLogThatIsNotTenTimesWorseAtTheLargestSize(t *testing.T) {
	with := []compare.Arm{armOf(1000, 240), armOf(1000, 192000)}
	if ok, _ := claim(claimCases)([]compare.Arm{armOf(1000, 0), armOf(9999, 0)}, with); ok {
		t.Fatal("claim accepted nine times")
	}
}

func TestClaimIgnoresTheBareLogAtSmallSizes(t *testing.T) {
	ok, _ := claim(claimCases)([]compare.Arm{armOf(1000, 0), armOf(20000, 0)}, []compare.Arm{armOf(1000, 240), armOf(1000, 192000)})
	if !ok {
		t.Fatal("a tie at the smallest size must not fail the claim")
	}
}

func TestClaimRejectsNoCasesAndMismatchedArms(t *testing.T) {
	if ok, _ := claim(nil)(nil, nil); ok {
		t.Fatal("an empty comparison held")
	}
	if ok, _ := claim(claimCases)([]compare.Arm{armOf(1000, 0)}, []compare.Arm{armOf(1000, 0)}); ok {
		t.Fatal("arms that do not line up with the cases held")
	}
}

func TestCasesCoverFourSizesWithDistinctSeeds(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != len(keySweep)*seedsPerPoint {
		t.Fatalf("cases: %d", len(cs))
	}
	seeds, ids := map[uint64]bool{}, map[string]bool{}
	for _, c := range cs {
		if c.Fault || seeds[c.Seed] || ids[c.ID] {
			t.Errorf("%s: fault, or a repeated seed or id", c.ID)
		}
		seeds[c.Seed], ids[c.ID] = true, true
	}
}

func TestReportClaimHoldsAndTheIndexLosesOnMemory(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	if r.Arms.With.All.Correct != 12 || r.Arms.Without.All.Correct != 12 {
		t.Fatal("an arm returned a wrong lookup")
	}
	if len(r.Params) != 1 || len(r.Params[0].Rows) != len(keySweep) {
		t.Fatalf("params: %+v", r.Params)
	}
	for _, row := range r.Params[0].Rows {
		if !row.Loses {
			t.Errorf("keys=%d: no loss shown, but the index always costs memory", row.Value)
		}
	}
}

func TestAnInvalidConfigMakesTheArmAnError(t *testing.T) {
	c := compare.Case{ID: "x", Seed: 1, Params: []compare.Param{{Name: paramKeys, Value: 0}}}
	if arm := runCase(c, true); arm.Err == "" {
		t.Fatal("zero keys produced a result")
	}
}
