package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestBoundsUseTheBitLengthAndRoundUp(t *testing.T) {
	// n+m = 200: bit length 8, so 20 x 200 x 8.
	if got := comparisonBound(200); got != 32000 {
		t.Fatalf("comparison bound %d", got)
	}
	// 2 x 200 / 16 = 25, plus a group of 3.
	if got := memoryBound(200, 16, 3); got != 28 {
		t.Fatalf("memory bound %d", got)
	}
	if got := memoryBound(201, 4, 0); got != 101 {
		t.Fatalf("memory bound rounds up: %d", got)
	}
}

func oneCase() []compare.Case {
	return []compare.Case{{ID: "a", Seed: 4001, Params: []compare.Param{{Name: paramN, Value: 100}, {Name: paramWorkers, Value: 4}}}}
}

// armValues builds an arm result from hand-set numbers.
func armValues(comparisons, peak int64, correct bool) compare.Arm {
	return compare.Arm{Correct: correct, Values: []int64{comparisons, peak}}
}

func TestClaimAcceptsAnArmWithinBothBounds(t *testing.T) {
	// n = m = 100: bound 20 x 200 x 8 = 32000 comparisons; 2 x 200 / 4 = 100 plus the group.
	cases := oneCase()
	left, right := inputsOf(configFor(cases[0], true))
	limit := memoryBound(200, 4, LargestGroup(left, right))
	if ok, s := claim(cases)([]compare.Arm{armValues(10000, 100, true)}, []compare.Arm{armValues(32000, limit, true)}); !ok {
		t.Fatalf("rejected an arm on both bounds: %s", s)
	}
}

func TestClaimRejectsEachWayToFail(t *testing.T) {
	cases := oneCase()
	left, right := inputsOf(configFor(cases[0], true))
	limit := memoryBound(200, 4, LargestGroup(left, right))
	tests := []struct {
		name          string
		without, with compare.Arm
	}{
		{"too many comparisons", armValues(10000, 100, true), armValues(32001, limit, true)},
		{"too much memory", armValues(10000, 100, true), armValues(100, limit+1, true)},
		{"with rows wrong", armValues(10000, 100, true), armValues(100, limit, false)},
		{"without rows wrong", armValues(10000, 100, false), armValues(100, limit, true)},
	}
	for _, tc := range tests {
		if ok, _ := claim(cases)([]compare.Arm{tc.without}, []compare.Arm{tc.with}); ok {
			t.Errorf("%s was accepted", tc.name)
		}
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 18 || cs[0].ID != "n0100-w01-1" || cs[17].ID != "n1600-w16-2" || cs[0].Seed != 4001 || cs[17].Seed != 4018 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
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

func TestSortMergeWinsOnComparisonsAndLosesOnMemoryWithOneWorker(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	var workers compare.ParamReport
	for _, p := range r.Params {
		if p.Name == paramWorkers {
			workers = p
		}
	}
	if len(workers.Rows) != 3 || !workers.Rows[0].Loses || workers.Rows[2].Loses {
		t.Fatalf("workers rows: %+v", workers.Rows)
	}
}

func TestEveryArmProducesTheRightRows(t *testing.T) {
	for _, c := range (pattern{}).Comparison().Cases {
		for _, with := range []bool{false, true} {
			if !runCase(c, with).Correct {
				t.Errorf("%s with=%v produced wrong rows", c.ID, with)
			}
		}
	}
}
