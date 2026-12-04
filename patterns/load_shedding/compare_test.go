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

func TestCorrectRejectsEveryKindOfFailure(t *testing.T) {
	cases := []struct {
		name string
		o    Outcome
		want bool
	}{
		{"all on time", Outcome{Sent: 10, InTime: 10}, true},
		{"some turned away, the rest on time", Outcome{Sent: 10, InTime: 6, Rejected: 4}, true},
		{"everything turned away", Outcome{Sent: 10, Rejected: 10}, true},
		{"one accepted request late", Outcome{Sent: 10, InTime: 9, Late: 1}, false},
		{"an accepted request never answered", Outcome{Sent: 10, InTime: 8, Rejected: 1}, false},
		{"late and turned away", Outcome{Sent: 10, InTime: 5, Late: 2, Rejected: 3}, false},
	}
	for _, c := range cases {
		if got := Correct(c.o); got != c.want {
			t.Errorf("%s: Correct = %v", c.name, got)
		}
	}
}

func TestMedianIsTheLowerMedian(t *testing.T) {
	if m, ok := medianOf([]int64{9, 1, 5, 3}); !ok || m != 3 {
		t.Fatalf("%d %v", m, ok)
	}
	if _, ok := medianOf(nil); ok {
		t.Fatal("a median of nothing")
	}
}

func TestCasesAreStableAndSplitIntoOverloadAndCalm(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != caseCount || cs[0].Seed != firstSeed || cs[0].ID != "l01" {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	for _, c := range cs {
		mean, _ := c.Param(paramMeanGap)
		if c.Fault && (mean < overloadGapLo || mean > overloadGapHi) || !c.Fault && (mean < calmGapLo || mean > calmGapHi) {
			t.Errorf("%s: fault=%v mean gap %d", c.ID, c.Fault, mean)
		}
	}
}

func TestGapsAreDrawnFromTheCaseSeedAndAverageTheMean(t *testing.T) {
	a, b := gapsFor(5, 6), gapsFor(5, 6)
	sum := int64(0)
	for i, g := range a {
		if g != b[i] || g < 1 || g > 11 {
			t.Fatalf("gap %d is %d", i, g)
		}
		sum += g
	}
	if mean := sum / int64(len(a)); mean < 5 || mean > 7 {
		t.Fatalf("mean gap %d", mean)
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

func TestBoundedServerKeepsItsGuaranteeInEveryCaseAndTheQueueDoesNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	with, without := r.Arms.With, r.Arms.Without
	if with.All.Correct != with.All.Cases {
		t.Errorf("the bounded server broke the guarantee in %d cases", with.All.Cases-with.All.Correct)
	}
	if without.NoFault.Correct != without.NoFault.Cases {
		t.Errorf("the unbounded queue failed %d calm cases", without.NoFault.Cases-without.NoFault.Correct)
	}
	if without.Fault.Correct != 0 {
		t.Errorf("the unbounded queue passed %d overload cases", without.Fault.Correct)
	}
}

func TestSweepShowsTheBoundThePromiseNeeds(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	rows := r.Sweep.Rows
	small, large := rows[0], rows[len(rows)-1]
	if small.Values[0] != 5 || small.Correct != small.Cases {
		t.Errorf("bound 5: %+v", small)
	}
	if large.Values[0] != 40 || large.Correct != 0 {
		t.Errorf("bound 40, which overruns the deadline: %+v", large)
	}
}

func TestBoundedServerStillServesUnderOverload(t *testing.T) {
	// Shedding must not pass by refusing everything: under 5x load it serves about one request in ten ms.
	c := compare.Case{ID: "x", Seed: 9, Fault: true, Params: []compare.Param{{Name: paramMeanGap, Value: 2}}}
	a := armFor(c, true, 0)
	if a.Acked < requests/10 || !a.Correct {
		t.Fatalf("%+v", a)
	}
}
