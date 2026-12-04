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

func TestCorrectRejectsEachWayToFail(t *testing.T) {
	good := Outcome{OpsDone: 2, Answers: []Answer{{Got: []int64{1, 2}, Want: []int64{1, 2}}}}
	if !Correct(good, 2) {
		t.Fatal("a complete run was rejected")
	}
	bad := []struct {
		name string
		o    Outcome
	}{
		{"missing packet", Outcome{OpsDone: 2, Answers: []Answer{{Got: []int64{1}, Want: []int64{1, 2}}}}},
		{"extra packet", Outcome{OpsDone: 2, Answers: []Answer{{Got: []int64{1, 2, 3}, Want: []int64{1, 2}}}}},
		{"operation not finished", Outcome{OpsDone: 1, Answers: good.Answers}},
	}
	for _, tc := range bad {
		if Correct(tc.o, 2) {
			t.Errorf("%s was accepted", tc.name)
		}
	}
}

func armOf(correct bool, lookups, writes int64) compare.Arm {
	return compare.Arm{Correct: correct, Values: []int64{lookups, writes, lookups + writes}}
}

func TestClaimAcceptsTheExpectedTrade(t *testing.T) {
	without := []compare.Arm{armOf(true, 80, 10)}
	with := []compare.Arm{armOf(true, 20, 14)}
	if ok, s := claim(without, with); !ok {
		t.Fatalf("rejected the trade: %s", s)
	}
}

func TestClaimRejectsEachWayToFail(t *testing.T) {
	tests := []struct {
		name          string
		without, with compare.Arm
	}{
		{"global lookups not cheaper", armOf(true, 80, 10), armOf(true, 80, 14)},
		{"local writes not cheaper", armOf(true, 80, 10), armOf(true, 20, 10)},
		{"global arm wrong", armOf(true, 80, 10), armOf(false, 20, 14)},
		{"local arm wrong", armOf(false, 80, 10), armOf(true, 20, 14)},
	}
	for _, tc := range tests {
		if ok, _ := claim([]compare.Arm{tc.without}, []compare.Arm{tc.with}); ok {
			t.Errorf("%s was accepted", tc.name)
		}
	}
	if ok, _ := claim(nil, nil); ok {
		t.Error("an empty comparison was accepted")
	}
}

func TestCasesCoverTheSweep(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 18 || cs[0].Seed != firstSeed {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	var shards, reads []int64
	for _, c := range cs {
		s, _ := c.Param(paramShards)
		r, _ := c.Param(paramReads)
		if !slices.Contains(shards, s) {
			shards = append(shards, s)
		}
		if !slices.Contains(reads, r) {
			reads = append(reads, r)
		}
	}
	if !slices.Equal(shards, shardSweep) || !slices.Equal(reads, readSweep) {
		t.Fatalf("swept values %v %v", shards, reads)
	}
}

func TestBothArmsGetTheSameWorkload(t *testing.T) {
	c := pattern{}.Comparison().Cases[7]
	a, b := configFor(c, false), configFor(c, true)
	if !slices.Equal(a.Preload, b.Preload) || !slices.Equal(a.Ops, b.Ops) || a.Global || !b.Global {
		t.Fatal("the arms differ in more than the index")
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

func TestSweepReadsCheaperWithGlobalWritesCheaperWithLocal(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim %+v", r.Claim)
	}
	if len(r.Params) != 2 {
		t.Fatalf("params %+v", r.Params)
	}
	reads := r.Params[1]
	lose, win := 0, 0
	for _, row := range reads.Rows {
		if row.Loses {
			lose++
		} else {
			win++
		}
	}
	if lose == 0 || win == 0 {
		t.Errorf("the global index should lose at some lookup shares and win at others: %+v", reads.Rows)
	}
}
