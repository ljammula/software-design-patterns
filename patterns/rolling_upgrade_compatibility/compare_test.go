package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectNeedsEveryMessageProcessed(t *testing.T) {
	if !Correct(Outcome{Sent: 6, Processed: 6}) || Correct(Outcome{Sent: 6, Processed: 5, Rejected: 1}) || Correct(Outcome{}) {
		t.Fatal("Correct misjudged an outcome")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "u01" || cs[39].ID != "u40" || cs[0].Seed != 1001 || cs[39].Seed != 1040 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		gap, _ := c.Param(paramGap)
		if c.Fault {
			faults++
			if gap < minGapMs {
				t.Errorf("%s is a fault case with gap %d", c.ID, gap)
			}
		} else if gap != 0 {
			t.Errorf("%s is a no-fault case with gap %d", c.ID, gap)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestUpgradeTimesFollowTheDrawnOrder(t *testing.T) {
	c := compare.Case{Params: []compare.Param{
		{Name: paramStart, Value: 50}, {Name: paramGap, Value: 10},
		{Name: "order_1", Value: 3}, {Name: "order_2", Value: 1}, {Name: "order_3", Value: 4}, {Name: "order_4", Value: 2},
	}}
	if got := upgradeTimes(c); !slices.Equal(got, []int64{60, 80, 50, 70}) {
		t.Fatalf("%v", got)
	}
}

func TestEveryOrderIsAPermutationAndNoFaultSwitchesBetweenRounds(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, false)}
		at := upgradeTimes(c)
		sorted := slices.Clone(at)
		slices.Sort(sorted)
		if sorted[0] != sorted[monitors-1] || sorted[0]%roundEveryMs != switchLagMs {
			t.Fatalf("seed %d: %v", seed, at)
		}
		f := compare.Case{Params: drawParams(seed, true)}
		seen := upgradeTimes(f)
		if len(seen) != monitors {
			t.Fatalf("seed %d: %v", seed, seen)
		}
		order := []int64{}
		for i := 1; i <= monitors; i++ {
			v, _ := f.Param(paramOrder + string(rune('0'+i)))
			order = append(order, v)
		}
		slices.Sort(order)
		if !slices.Equal(order, []int64{1, 2, 3, 4}) {
			t.Fatalf("seed %d: order %v", seed, order)
		}
	}
}

func TestEventCapMakesTheArmAnError(t *testing.T) {
	c := (pattern{}).Comparison().Cases[0]
	if capped := armFor(c, true, 5); capped.Err == "" || capped.Events != 5 {
		t.Fatalf("%+v", capped)
	}
	if free := armFor(c, true, 0); free.Err != "" || free.Events <= 5 {
		t.Fatalf("%+v", free)
	}
}

func TestTolerantReadersProcessEverythingStrictOnesDoNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the tolerant arm lost messages in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct >= wo.Fault.Cases {
		t.Error("the strict arm never failed")
	}
	if wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("the strict arm failed with no mixed fleet")
	}
}
