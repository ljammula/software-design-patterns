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

func TestCasesAreStableAndCoverTheGrid(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 54 || cs[0].Seed != firstSeed || cs[53].Seed != firstSeed+53 || cs[0].ID != "k0-s000-d04-1" {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	for _, c := range cs {
		if c.Fault {
			t.Errorf("%s is a fault case in a cost comparison", c.ID)
		}
	}
}

// arms builds one case's two arms from the numbers the claim reads.
func arms(rangeLoad, hashLoad, rangeScan, hashScan int64) (compare.Arm, compare.Arm) {
	absent := rangeScan == 0
	mk := func(load, scan int64) compare.Arm {
		return compare.Arm{Correct: true, Values: []int64{load, scan}, Absent: []bool{false, absent}}
	}
	return mk(rangeLoad, rangeScan), mk(hashLoad, hashScan)
}

func cases(patterns ...int64) []compare.Case {
	var cs []compare.Case
	for _, p := range patterns {
		cs = append(cs, compare.Case{ID: "x", Params: []compare.Param{{Name: paramPattern, Value: p}, {Name: paramShards, Value: 4}}})
	}
	return cs
}

func TestClaimAcceptsTheExpectedShape(t *testing.T) {
	r, h := arms(4000, 1050, 100, 400)
	ok, _ := claim(cases(KeysSequential))([]compare.Arm{r}, []compare.Arm{h})
	if !ok {
		t.Fatal("rejected a case with the expected shape")
	}
}

func TestClaimRejectsEachWayTheShapeCanBreak(t *testing.T) {
	broken := []struct {
		name string
		v    [4]int64
	}{
		{"hash is uneven", [4]int64{4000, 1400, 100, 400}},
		{"the burst did not heat up", [4]int64{1200, 1050, 100, 400}},
		{"a range scan was wide", [4]int64{4000, 1050, 300, 400}},
		{"a hash scan was narrow", [4]int64{4000, 1050, 100, 200}},
	}
	for _, b := range broken {
		r, h := arms(b.v[0], b.v[1], b.v[2], b.v[3])
		if ok, _ := claim(cases(KeysSequential))([]compare.Arm{r}, []compare.Arm{h}); ok {
			t.Errorf("%s was accepted", b.name)
		}
	}
	// no sequential case, or no scan case, leaves nothing to support the claim
	r, h := arms(1000, 1000, 100, 400)
	if ok, _ := claim(cases(KeysRandom))([]compare.Arm{r}, []compare.Arm{h}); ok {
		t.Error("a sweep without a sequential case was accepted")
	}
	r, h = arms(4000, 1050, 0, 0)
	if ok, _ := claim(cases(KeysSequential))([]compare.Arm{r}, []compare.Arm{h}); ok {
		t.Error("a sweep without scans was accepted")
	}
}

func TestRunCaseReportsAbsentScanCostWithoutScans(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	a := runCase(cs[0], true) // key pattern 0, no scans
	if !a.Absent[1] || a.Absent[0] || a.Err != "" {
		t.Fatalf("%+v", a)
	}
}

func TestSweepSupportsWhereHashLosesAndWins(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim: %+v", r.Claim)
	}
	byName := map[string]compare.ParamReport{}
	for _, p := range r.Params {
		byName[p.Name] = p
	}
	scans := byName[paramScans].Rows
	if len(scans) != 3 || scans[0].Loses || !scans[1].Loses || !scans[2].Loses {
		t.Fatalf("scan rows: %+v", scans)
	}
	pat := byName[paramPattern].Rows
	if pat[KeysSequential].Loses || pat[KeysSequential].With[0] >= pat[KeysSequential].Without[0] {
		t.Fatalf("hashing did not win on a sequential burst: %+v", pat[KeysSequential])
	}
}

func TestEveryCaseRunsWithoutError(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Arms.With.All.Errors != 0 || r.Arms.Without.All.Errors != 0 || r.Arms.With.All.Cases != 54 {
		t.Fatalf("%+v", r.Arms)
	}
}
