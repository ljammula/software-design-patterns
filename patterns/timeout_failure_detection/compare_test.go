package main

import (
	"fmt"
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestFalseSuspicionsIgnoreSuspicionsAfterTheRadioDied(t *testing.T) {
	late := Outcome{Suspicions: []int64{3000, 3100}, SuspectedEnd: true}
	if FalseSuspicions(late, 3000) != 0 {
		t.Fatal("a suspicion at the moment of death counted as false")
	}
}

func TestCasesCoverEveryPairOfSweepValues(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != len(spreadSweep)*len(fixedSweep)*seedsPerPoint {
		t.Fatalf("%d cases", len(cs))
	}
	seen := map[string]bool{}
	for _, c := range cs {
		a, _ := c.Param(paramSpread)
		b, _ := c.Param(paramFixed)
		seen[fmt.Sprint(a, "/", b)] = true
	}
	if len(seen) != 9 {
		t.Fatalf("%d distinct pairs, want 9", len(seen))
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

func TestEveryCaseStaysInsideTheEventCap(t *testing.T) {
	for _, c := range (pattern{}).Comparison().Cases {
		if a := runCase(c, false); a.Events > 200000 {
			t.Fatalf("%s took %d events", c.ID, a.Events)
		}
	}
}

func TestClaimRejectsAnAdaptiveArmThatIsNoBetter(t *testing.T) {
	cases := []compare.Case{{ID: "a", Params: []compare.Param{{Name: paramSpread, Value: 300}, {Name: paramFixed, Value: 150}}}}
	without := []compare.Arm{{Values: []int64{40, 100}}}
	for _, with := range [][]compare.Arm{
		{{Values: []int64{40, 300}}}, // as many false suspicions as the fixed arm
		{{Values: []int64{41, 300}}}, // more
		{{Values: []int64{4, 300}}},  // fewer, but over the cap of 3
	} {
		if ok, _ := claim(cases)(without, with); ok {
			t.Errorf("claim held for %v", with[0].Values)
		}
	}
	if ok, _ := claim(cases)(without, []compare.Arm{{Values: []int64{1, 300}}}); !ok {
		t.Error("claim rejected a clear win")
	}
}

func TestClaimIgnoresCasesWhereTheFixedTimeoutIsLongEnough(t *testing.T) {
	cases := []compare.Case{{ID: "a", Params: []compare.Param{{Name: paramSpread, Value: 20}, {Name: paramFixed, Value: 400}}}}
	without := []compare.Arm{{Values: []int64{0, 300}}}
	with := []compare.Arm{{Values: []int64{1, 50}}}
	if ok, _ := claim(cases)(without, with); ok {
		t.Fatal("a claim with no covered case held")
	}
}

func TestComparisonHoldsAndShowsWhereTheAdaptiveArmLoses(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Claim == nil || !r.Claim.OK {
		t.Fatalf("claim %+v", r.Claim)
	}
	if r.Arms.With.All.Errors != 0 || r.Arms.Without.All.Errors != 0 {
		t.Fatal("an arm errored")
	}
	loses := 0
	for _, p := range r.Params {
		for _, row := range p.Rows {
			if row.Loses {
				loses++
			}
		}
	}
	if loses == 0 {
		t.Fatal("no swept value shows the adaptive arm losing")
	}
}
