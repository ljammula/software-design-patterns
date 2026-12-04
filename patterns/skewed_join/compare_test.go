package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestComparisonIsAValidSpec(t *testing.T) {
	if err := compare.Validate(pattern{}.Comparison()); err != nil {
		t.Fatal(err)
	}
}

func casesWithSkew(skews ...int64) []compare.Case {
	var cs []compare.Case
	for _, s := range skews {
		cs = append(cs, compare.Case{ID: "c", Params: []compare.Param{{Name: paramSkew, Value: s}}})
	}
	return cs
}

// armOf builds an arm result from hand-set numbers: busiest worker, records sent, extra copies.
func armOf(correct bool, busiest, sent, copies int64) compare.Arm {
	return compare.Arm{Correct: correct, Values: []int64{busiest, sent, copies}}
}

func TestClaimAcceptsLighterWhenSkewedAndATieWhenNot(t *testing.T) {
	cases := casesWithSkew(0, 60)
	without := []compare.Arm{armOf(true, 90, 600, 0), armOf(true, 300, 600, 0)}
	with := []compare.Arm{armOf(true, 90, 600, 0), armOf(true, 100, 607, 7)}
	if ok, s := claim(cases)(without, with); !ok {
		t.Fatalf("rejected: %s", s)
	}
}

func TestClaimRejectsEachWayToFail(t *testing.T) {
	cases := casesWithSkew(60)
	tests := []struct {
		name          string
		without, with compare.Arm
	}{
		{"salted arm not lighter when skewed", armOf(true, 300, 600, 0), armOf(true, 300, 607, 7)},
		{"salted arm heavier", armOf(true, 300, 600, 0), armOf(true, 301, 607, 7)},
		{"salted rows wrong", armOf(true, 300, 600, 0), armOf(false, 100, 607, 7)},
		{"plain rows wrong", armOf(false, 300, 600, 0), armOf(true, 100, 607, 7)},
	}
	for _, tc := range tests {
		if ok, _ := claim(cases)([]compare.Arm{tc.without}, []compare.Arm{tc.with}); ok {
			t.Errorf("%s was accepted", tc.name)
		}
	}
	if ok, _ := claim(nil)(nil, nil); ok {
		t.Error("an empty comparison was accepted")
	}
}

func TestCasesCoverTheSweep(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 24 || cs[0].Seed != firstSeed {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	var skews, workers []int64
	for _, c := range cs {
		s, _ := c.Param(paramSkew)
		w, _ := c.Param(paramWorkers)
		if !slices.Contains(skews, s) {
			skews = append(skews, s)
		}
		if !slices.Contains(workers, w) {
			workers = append(workers, w)
		}
	}
	if !slices.Equal(skews, skewSweep) || !slices.Equal(workers, workerSweep) {
		t.Fatalf("swept values %v %v", skews, workers)
	}
}

func TestEventCapMakesTheArmAnError(t *testing.T) {
	c := pattern{}.Comparison().Cases[0]
	capped := armFor(c, true, 5)
	if capped.Err == "" || capped.Events != 5 {
		t.Fatalf("%+v", capped)
	}
	if free := armFor(c, true, 0); free.Err != "" || free.Events <= 5 {
		t.Fatalf("%+v", free)
	}
}

func TestSweepSaltingWinsOnLoadAndLosesOnRecordsSent(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim %+v", r.Claim)
	}
	for _, row := range r.Params[0].Rows {
		if row.Loses {
			t.Errorf("salting lost on the busiest worker at skew %d: %+v", row.Value, row)
		}
	}
	for _, row := range r.Params[1].Rows {
		if !row.Loses {
			t.Errorf("salting did not pay for its copies in records sent at %d workers: %+v", row.Value, row)
		}
	}
}
