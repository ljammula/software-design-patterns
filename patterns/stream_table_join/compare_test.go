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

func TestCorrectNeedsEveryExitBilledAtTheRateInForce(t *testing.T) {
	cfg := Config{Exits: twoExits(), Changes: []RateChange{{At: 90, Lot: 1, Rate: 9}}}
	good := Outcome{Bills: []Bill{{Exit: 0, Rate: 6}, {Exit: 1, Rate: 9}}}
	if !Correct(good, cfg) {
		t.Fatal("matching bills were rejected")
	}
	if Correct(Outcome{Bills: []Bill{{Exit: 0, Rate: 6}, {Exit: 1, Rate: 6}}}, cfg) {
		t.Fatal("an out-of-date rate was accepted")
	}
	if Correct(Outcome{Bills: good.Bills[:1]}, cfg) {
		t.Fatal("a missing bill was accepted")
	}
	if Correct(Outcome{}, cfg) {
		t.Fatal("billing nothing was accepted")
	}
}

func TestCasesAreStableAndOnlyFaultCasesChangeARate(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "s01" || cs[39].ID != "s40" || cs[0].Seed != firstSeed {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		n := len(caseChanges(c))
		if c.Fault {
			faults++
			if n < 1 || n > maxChanges {
				t.Errorf("%s is a fault case with %d changes", c.ID, n)
			}
		} else if n != 0 {
			t.Errorf("%s is a no-fault case with %d changes", c.ID, n)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

// TestEveryDrawnChangeKeepsClearOfTheExits checks the property the comparison relies on: a change lands at least
// 11 ms from every exit, so it reaches the service on the same side of each exit as it happened.
func TestEveryDrawnChangeKeepsClearOfTheExits(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		seen := map[int64]bool{}
		for _, ch := range drawChanges(sim.NewWorld(seed, sim.Options{}).Stream("faults")) {
			for i := 0; i < exitCount; i++ {
				e := firstExitMs + int64(i)*exitGapMs
				if d := ch.At - e; d > -slotMargin && d < slotMargin {
					t.Fatalf("seed %d: change at %d is %d ms from the exit at %d", seed, ch.At, d, e)
				}
			}
			slot := (ch.At + exitGapMs - firstExitMs - slotMargin) / exitGapMs
			if seen[slot] {
				t.Fatalf("seed %d: two changes in slot %d", seed, slot)
			}
			seen[slot] = true
			if ch.At < 1 || ch.At > firstExitMs+5*exitGapMs+slotMargin+slotOffsetMax {
				t.Fatalf("seed %d: change at %d", seed, ch.At)
			}
		}
	}
}

func TestADrawnChangeAlwaysChangesTheRate(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		last := StartRates
		for _, ch := range drawChanges(sim.NewWorld(seed, sim.Options{}).Stream("faults")) {
			if ch.Rate == last[ch.Lot] || ch.Rate < rateLo || ch.Rate > rateHi+1 {
				t.Fatalf("seed %d: lot %d goes from %d to %d", seed, ch.Lot, last[ch.Lot], ch.Rate)
			}
			last[ch.Lot] = ch.Rate
		}
	}
}

func TestBothArmsSeeTheSameExits(t *testing.T) {
	c := pattern{}.Comparison().Cases[3]
	a, b := caseConfig(c, false), caseConfig(c, true)
	for i := range a.Exits {
		if a.Exits[i] != b.Exits[i] {
			t.Fatalf("exit %d differs: %+v and %+v", i, a.Exits[i], b.Exits[i])
		}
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

func TestTheStreamArmIsRightInEveryCaseAndTheOnceReadTableIsNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the stream arm billed wrongly in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases || wo.Fault.Correct == 0 {
		t.Errorf("the once-read arm was right in %d of %d fault cases: need both", wo.Fault.Correct, wo.Fault.Cases)
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm billed wrongly with no change")
	}
	if w.All.Acked != w.All.Attempted || wo.All.Acked != wo.All.Attempted {
		t.Error("an arm left an exit unbilled")
	}
}

func TestEverySeedFromOneToTwoHundredBillsRightWithTheStream(t *testing.T) {
	failed := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{ID: "x", Seed: seed, Fault: true, Params: changeParams(seed, true)}
		if a := armFor(c, true, 0); !a.Correct || a.Err != "" {
			failed++
		}
	}
	if failed != 0 {
		t.Fatalf("the stream arm billed wrongly in %d of 200 seeds", failed)
	}
}
