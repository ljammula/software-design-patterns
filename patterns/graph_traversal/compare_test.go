package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func armOf(trips, ms, reads, longest int64) compare.Arm {
	return compare.Arm{Correct: true, Values: []int64{trips, ms, reads, longest}}
}

func caseOf(depth int64) compare.Case {
	return compare.Case{ID: "c", Seed: 1, Params: []compare.Param{{Name: paramDepth, Value: depth}, {Name: paramFan, Value: 4}}}
}

var claimCases = []compare.Case{caseOf(1), caseOf(3)}

func TestClaimHoldsWhenOneTripSameReadsAndSoonerFromDepthThree(t *testing.T) {
	ok, statement := claim(claimCases)(
		[]compare.Arm{armOf(1, 12, 1, 1), armOf(21, 236, 21, 1)},
		[]compare.Arm{armOf(1, 12, 1, 1), armOf(1, 25, 21, 21)})
	if !ok {
		t.Fatalf("claim rejected: %s", statement)
	}
}

func TestClaimRejectsMoreThanOneRoundTrip(t *testing.T) {
	ok, _ := claim(claimCases)(
		[]compare.Arm{armOf(1, 12, 1, 1), armOf(21, 236, 21, 1)},
		[]compare.Arm{armOf(2, 12, 1, 1), armOf(1, 25, 21, 21)})
	if ok {
		t.Fatal("claim accepted two round trips")
	}
}

func TestClaimRejectsADifferenceInServerWork(t *testing.T) {
	without := []compare.Arm{armOf(1, 12, 1, 1), armOf(21, 236, 21, 1)}
	if ok, _ := claim(claimCases)(without, []compare.Arm{armOf(1, 12, 1, 1), armOf(1, 25, 20, 20)}); ok {
		t.Fatal("claim accepted a server that read fewer lists")
	}
	if ok, _ := claim(claimCases)(without, []compare.Arm{armOf(1, 12, 1, 1), armOf(1, 25, 22, 22)}); ok {
		t.Fatal("claim accepted a server that read more lists")
	}
}

func TestClaimRejectsADeepCaseThatIsNotSooner(t *testing.T) {
	without := []compare.Arm{armOf(1, 12, 1, 1), armOf(21, 236, 21, 1)}
	if ok, _ := claim(claimCases)(without, []compare.Arm{armOf(1, 12, 1, 1), armOf(1, 236, 21, 21)}); ok {
		t.Fatal("claim accepted a tie at depth 3")
	}
	if ok, _ := claim(claimCases)(without, []compare.Arm{armOf(1, 12, 1, 1), armOf(1, 300, 21, 21)}); ok {
		t.Fatal("claim accepted a slower query at depth 3")
	}
}

func TestClaimDoesNotRequireASoonerAnswerAtDepthOne(t *testing.T) {
	ok, _ := claim(claimCases)(
		[]compare.Arm{armOf(1, 12, 1, 1), armOf(21, 236, 21, 1)},
		[]compare.Arm{armOf(1, 13, 1, 1), armOf(1, 25, 21, 21)})
	if !ok {
		t.Fatal("a tie or small loss at depth 1 must not fail the claim")
	}
}

func TestClaimRejectsNoCasesAndAClaimWithNoDeepCase(t *testing.T) {
	if ok, _ := claim(nil)(nil, nil); ok {
		t.Fatal("an empty comparison held")
	}
	if ok, _ := claim([]compare.Case{caseOf(1)})([]compare.Arm{armOf(1, 12, 1, 1)}, []compare.Arm{armOf(1, 12, 1, 1)}); ok {
		t.Fatal("a claim with no case at depth 3 or more held")
	}
}

func TestCasesCoverEveryCombinationWithDistinctSeeds(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if want := len(depthSweep) * len(fanSweep) * seedsPerPoint; len(cs) != want {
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

func TestReportClaimHoldsAndTheQueryLosesOnTheLongestRequest(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	n := int64(len(pattern{}.Comparison().Cases))
	if r.Arms.With.All.Correct != n || r.Arms.Without.All.Correct != n {
		t.Fatal("an arm returned a wrong set")
	}
	if len(r.Params) != 2 {
		t.Fatalf("params: %d", len(r.Params))
	}
	for _, p := range r.Params {
		for _, row := range p.Rows {
			if p.Name == paramDepth && row.Value == 1 {
				if row.Loses {
					t.Errorf("depth 1: both arms do the same work, no loss expected")
				}
				continue
			}
			if !row.Loses {
				t.Errorf("%s=%d: no loss shown, but a deep query holds the server longer", p.Name, row.Value)
			}
		}
	}
}

func TestAnInvalidCaseMakesTheArmAnError(t *testing.T) {
	c := compare.Case{ID: "x", Seed: 1, Params: []compare.Param{{Name: paramDepth, Value: 0}, {Name: paramFan, Value: 4}}}
	if arm := runCase(c, true); arm.Err == "" {
		t.Fatal("a question of depth 0 produced a result")
	}
	c = compare.Case{ID: "x", Seed: 1, Params: []compare.Param{{Name: paramDepth, Value: 2}, {Name: paramFan, Value: 0}}}
	if arm := runCase(c, true); arm.Err == "" {
		t.Fatal("a graph with no references produced a result")
	}
}
