package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func settled(aunt, cousin edit, f1, f2 []string) Outcome {
	return Outcome{
		AuntAcked: aunt.acked, AuntHeld: aunt.held, CousinAcked: cousin.acked, CousinHeld: cousin.held,
		Final: [2][]string{f1, f2}, Settled: true,
	}
}

var (
	aunt           = edit{value: auntMeal, acked: true}
	cousinSawAunt  = edit{value: cousinMeal, held: []string{auntMeal}, acked: true}
	cousinSawNone  = edit{value: cousinMeal, acked: true}
	cousinNotAcked = edit{value: cousinMeal}
)

func TestCorrectRejectsALostEditWithNoSibling(t *testing.T) {
	bad := []Outcome{
		settled(aunt, cousinSawNone, []string{auntMeal}, []string{auntMeal}),             // the cousin's edit vanished
		settled(aunt, cousinSawNone, []string{cousinMeal}, []string{cousinMeal}),         // the aunt's edit vanished
		settled(aunt, cousinSawAunt, []string{auntMeal}, []string{auntMeal}),             // the later edit lost to the earlier
		settled(aunt, cousinSawNone, []string{auntMeal, cousinMeal}, []string{auntMeal}), // one copy never got the sibling
		settled(aunt, cousinSawNone, nil, nil),                                           // nothing held at all
		{AuntAcked: true, CousinAcked: true, Final: [2][]string{{auntMeal}, {auntMeal}}}, // never settled
	}
	for i, o := range bad {
		if Correct(o) {
			t.Errorf("case %d: a lost edit was accepted", i)
		}
	}
}

func TestCorrectAcceptsSiblingsReplacementAndUnacknowledgedEdits(t *testing.T) {
	ok := []Outcome{
		settled(aunt, cousinSawNone, []string{auntMeal, cousinMeal}, []string{auntMeal, cousinMeal}), // both kept as siblings
		settled(aunt, cousinSawAunt, []string{cousinMeal}, []string{cousinMeal}),                     // replaced by an edit that saw it
		settled(aunt, cousinNotAcked, []string{auntMeal}, []string{auntMeal}),                        // the cousin was never told it worked
		settled(edit{value: auntMeal}, cousinNotAcked, nil, nil),                                     // nothing acknowledged, nothing owed
	}
	for i, o := range ok {
		if !Correct(o) {
			t.Errorf("case %d was rejected", i)
		}
	}
}

func TestProgressCountsAcknowledgedEdits(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{AuntAcked: true}) != 1 || progress(Outcome{AuntAcked: true, CousinAcked: true}) != 2 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "v01" || cs[39].ID != "v40" || cs[0].Seed != 4001 || cs[39].Seed != 4040 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		if c.Fault {
			faults++
		} else if len(caseFaults(c)) != 0 {
			t.Errorf("%s is a no-fault case with faults", c.ID)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestEveryFaultCaseCarriesAFaultAndDrawsStayInRange(t *testing.T) {
	cutOnly, skewOnly := 0, 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		if len(caseFaults(c)) == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		at, _ := c.Param(paramCousinAt)
		heal, _ := c.Param(paramHealAt)
		skew, _ := c.Param(paramSkew)
		if at < cousinLoMs || at > cousinHiMs || (heal != 0 && (heal < healLoMs || heal > healHiMs)) || (skew != 0 && (skew < skewLoMs || skew > skewHiMs)) {
			t.Fatalf("seed %d: at %d heal %d skew %d", seed, at, heal, skew)
		}
		if heal != 0 && skew == 0 {
			cutOnly++
		}
		if heal == 0 && skew != 0 {
			skewOnly++
		}
	}
	if cutOnly == 0 || skewOnly == 0 {
		t.Errorf("cut-only %d, skew-only %d: a fault kind is never drawn alone", cutOnly, skewOnly)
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

func TestVersionVectorsAreCorrectInEveryCaseAndClockStampsFailSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("version vectors lost an edit in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("clock stamps never lost an edit, so the comparison teaches nothing")
	}
	if wo.Fault.Correct == 0 {
		t.Error("clock stamps lost an edit in every fault case: the cases are rigged")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("version vectors acknowledged %d of %d edits", w.All.Acked, w.All.Attempted)
	}
	if w.All.Metrics[1].Min <= wo.All.Metrics[1].Min {
		t.Error("version vectors cost no extra bytes")
	}
}

func TestACutThatHealsBeforeTheCousinEditsLosesNothingEvenWithClockStamps(t *testing.T) {
	// the cut ends at 40 ms and the gossip at 50 ms carries the aunt's edit across before the cousin edits at 120 ms
	c := compare.Case{Seed: 1, Fault: true, Params: []compare.Param{{Name: paramCousinAt, Value: 120}, {Name: paramHealAt, Value: 40}, {Name: paramSkew, Value: 0}}}
	if arm := runCase(c, false); !arm.Correct {
		t.Fatal("an edit made after the sync was lost")
	}
	if len(caseFaults(c)) != 1 {
		t.Fatal("the cut was not built")
	}
}

// Settling must not rest on one gossip tick: after the latest heal the copies keep passing state for
// several rounds, and the final look comes after the last of them has had time to arrive.
func TestGossipOutlastsTheLatestHealByAtLeastThreeRounds(t *testing.T) {
	if rounds := (gossipUntilMs - healHiMs) / gossipEveryMs; rounds < 3 {
		t.Fatalf("only %d gossip rounds after the latest heal", rounds)
	}
	if finalAtMs <= gossipUntilMs+gossipEveryMs {
		t.Fatalf("the final look at %d ms leaves no time for the last round", finalAtMs)
	}
	if finalAtMs >= runUntilMs {
		t.Fatalf("the final look at %d ms is after the run ends at %d ms", finalAtMs, runUntilMs)
	}
}
