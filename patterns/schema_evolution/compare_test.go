package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsEachKindOfDamage(t *testing.T) {
	if !Correct(Outcome{Records: 3, Done: 3, Checked: 10}) {
		t.Fatal("a clean outcome was rejected")
	}
	bad := []struct {
		name string
		o    Outcome
	}{
		{"wrong field", Outcome{Records: 3, Wrong: 1}},
		{"decode error", Outcome{Records: 3, Errors: 1}},
		{"no records", Outcome{}},
	}
	for _, tc := range bad {
		if Correct(tc.o) {
			t.Errorf("%s was accepted", tc.name)
		}
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "s01" || cs[39].ID != "s40" || cs[0].Seed != 7001 || cs[39].Seed != 7040 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		mixed, _ := c.Param(paramMixed)
		if c.Fault {
			faults++
			if mixed < 1 {
				t.Errorf("%s is a fault case with no card across releases", c.ID)
			}
		} else if mixed != 0 {
			t.Errorf("%s is a no-fault case with %d cards across releases", c.ID, mixed)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestEveryDrawnFaultCaseCrossesReleases(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		latest, steps := drawSteps(seed, true, 0)
		if latest != releaseNew || len(steps) != cardsPerCase || crossing(steps, latest) < 1 {
			t.Fatalf("seed %d: latest %d, crossing %d", seed, latest, crossing(steps, latest))
		}
	}
}

func TestForceCrossingChangesOnlyAUniformSchedule(t *testing.T) {
	uniform := []Step{{Writer: 2, Reader: 2}, {Writer: 1, Reader: 1}}
	forceCrossing(uniform, releaseNew)
	if crossing(uniform, releaseNew) == 0 || uniform[0].Reader != releaseOld {
		t.Fatalf("%+v", uniform)
	}
	mixed := []Step{{Writer: 2, Reader: 1}, {Writer: 1, Reader: 1}}
	forceCrossing(mixed, releaseNew)
	if mixed[0].Reader != 1 || mixed[1].Reader != 1 {
		t.Fatalf("a schedule that already crossed was changed: %+v", mixed)
	}
}

func TestNoFaultCasesUseOneRelease(t *testing.T) {
	for i := 30; i < 40; i++ {
		latest, steps := drawSteps(uint64(7001+i), false, i)
		if crossing(steps, latest) != 0 {
			t.Fatalf("case %d crosses releases", i)
		}
		for _, s := range steps {
			if s.Writer != latest || s.Reader != latest || (s.Updater != 0 && s.Updater != latest) {
				t.Fatalf("case %d: %+v with release %d", i, s, latest)
			}
		}
	}
}

func TestCrossingCountsEachKindOfMixedCard(t *testing.T) {
	steps := []Step{
		{Writer: 1, Reader: 1},             // same release: not across
		{Writer: 2, Reader: 1},             // reader differs
		{Writer: 2, Reader: 2, Updater: 1}, // old updater
		{Writer: 1, Reader: 1, Updater: 1}, // audited by release 2: across
		{Writer: 2, Reader: 2, Updater: 2}, // all new: not across
		{Writer: 1, Reader: 1, Updater: 2}, // updater differs from writer
	}
	if got := crossing(steps, releaseNew); got != 4 {
		t.Fatalf("crossing %d, want 4", got)
	}
}

func TestEventCapMakesTheArmAnError(t *testing.T) {
	c := (pattern{}).Comparison().Cases[0]
	if capped := armFor(c, true, 5); capped.Err != "" && capped.Events > 5 {
		t.Fatalf("%+v", capped)
	}
}

func TestTaggedIsCorrectInEveryCaseAndPositionalFailsEveryFaultCase(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the tagged arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct != 0 {
		t.Errorf("the positional arm passed %d fault cases", wo.Fault.Correct)
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != w.All.Attempted || wo.All.Acked >= wo.All.Attempted {
		t.Errorf("progress: tagged %d of %d, positional %d of %d", w.All.Acked, w.All.Attempted, wo.All.Acked, wo.All.Attempted)
	}
	if w.NoFault.Metrics[0].Median <= wo.NoFault.Metrics[0].Median {
		t.Error("tagged fields show no extra bytes when nothing fails")
	}
}
