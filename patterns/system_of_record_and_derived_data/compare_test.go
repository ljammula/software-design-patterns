package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestComparisonIsAValidSpec(t *testing.T) {
	if err := compare.Validate(pattern{}.Comparison()); err != nil {
		t.Fatal(err)
	}
}

func TestCorrectIsTheIndexEqualToTheDerivedRecord(t *testing.T) {
	good := Outcome{Record: map[string]string{"p1": "Mint"}, Index: map[string]string{"p1": "mint"}}
	missing := Outcome{Record: map[string]string{"p1": "Mint"}, Index: map[string]string{}}
	stale := Outcome{Record: map[string]string{"p1": "Mint 2"}, Index: map[string]string{"p1": "mint"}}
	extra := Outcome{Record: map[string]string{}, Index: map[string]string{"p1": "mint"}}
	if !Correct(good) || Correct(missing) || Correct(stale) || Correct(extra) {
		t.Fatal("Correct does not follow the index equalling the derived record")
	}
}

func TestCasesAreStableAndEveryFaultCaseCarriesACrash(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != caseCount || cs[0].Seed != firstSeed || cs[0].ID != "s01" {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	for _, c := range cs {
		crashes := len(caseFaults(c))
		if c.Fault && crashes == 0 || !c.Fault && crashes != 0 {
			t.Errorf("%s: fault=%v with %d crashes", c.ID, c.Fault, crashes)
		}
	}
}

func TestCaseCrashesAreTheSameFaultKindTheExampleUses(t *testing.T) {
	c := compare.Case{Params: []compare.Param{
		{Name: paramAppCrash, Value: 50}, {Name: paramAppDown, Value: 30},
		{Name: paramIndexCrash, Value: 100}, {Name: paramIndexDown, Value: 40},
	}}
	fs := caseFaults(c)
	want := []sim.Fault{sim.Crash(appNode, 50, 80), sim.Crash(indexNode, 100, 140)}
	if len(fs) != 2 || fs[0] != want[0] || fs[1] != want[1] {
		t.Fatalf("%+v", fs)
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

func TestDerivedIndexIsConsistentInEveryCaseAndTheTwoWriteIndexFailsSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Arms.With.All.Correct != r.Arms.With.All.Cases {
		t.Errorf("the derived index diverged in %d cases", r.Arms.With.All.Cases-r.Arms.With.All.Correct)
	}
	if r.Arms.Without.NoFault.Correct != r.Arms.Without.NoFault.Cases {
		t.Errorf("the two-write index diverged without a crash")
	}
	if r.Arms.Without.Fault.Correct == r.Arms.Without.Fault.Cases {
		t.Error("the two-write index never diverged under a crash")
	}
}

func TestDerivedIndexPaysInMessagesNotInEdits(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Arms.With.NoFault.Metrics[0].Median <= r.Arms.Without.NoFault.Metrics[0].Median {
		t.Error("polling the log cost no extra messages")
	}
	if r.Arms.With.NoFault.Acked != r.Arms.Without.NoFault.Acked {
		t.Errorf("edits confirmed differ without a crash: %d against %d", r.Arms.With.NoFault.Acked, r.Arms.Without.NoFault.Acked)
	}
}
