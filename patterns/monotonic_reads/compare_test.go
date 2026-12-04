package main

import (
	"strconv"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

func shown(version int64) Reading { return Reading{Done: true, Version: version} }

func TestCorrectRejectsAVersionThatGoesDown(t *testing.T) {
	cases := []Outcome{
		{Readings: [refreshes]Reading{shown(2), shown(1), shown(2)}},
		{Readings: [refreshes]Reading{shown(1), shown(3), shown(2)}},
		{Readings: [refreshes]Reading{shown(3), {}, shown(2)}}, // an unanswered refresh in between does not reset the bar
	}
	for i, o := range cases {
		if Correct(o) {
			t.Errorf("case %d: a version that went down was accepted", i)
		}
	}
}

func TestCorrectAcceptsRisingEqualAndUnanswered(t *testing.T) {
	ok := []Outcome{
		{Readings: [refreshes]Reading{shown(1), shown(1), shown(2)}},
		{Readings: [refreshes]Reading{shown(2), shown(2), shown(2)}},
		{Readings: [refreshes]Reading{shown(2), {}, {}}},
		{},
	}
	for i, o := range ok {
		if !Correct(o) {
			t.Errorf("case %d was rejected", i)
		}
	}
}

func TestProgressCountsAnsweredRefreshes(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{Readings: [refreshes]Reading{shown(1), {}, shown(1)}}) != 2 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "m01" || cs[39].ID != "m40" || cs[0].Seed != 3001 || cs[39].Seed != 3040 {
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

func TestEveryFaultCaseCarriesAFaultAndConsecutiveReadsDiffer(t *testing.T) {
	forced := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		if len(caseFaults(c)) == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		l2, _ := c.Param(paramLagR2)
		l3, _ := c.Param(paramLagR3)
		if l2 != 0 && l3 == 0 {
			forced++
		}
		cfg := caseConfig(c, true)
		for i := 1; i < refreshes; i++ {
			if cfg.Targets[i] == cfg.Targets[i-1] {
				t.Fatalf("seed %d: refresh %d repeats the copy %s", seed, i, cfg.Targets[i])
			}
		}
		for _, p := range c.Params {
			if p.Name != paramLagR2 && p.Name != paramLagR3 && (p.Value < 1 || p.Value > 3) {
				t.Fatalf("seed %d: %s = %d", seed, p.Name, p.Value)
			}
		}
	}
	if forced == 0 {
		t.Error("no seed exercised the single-lag path")
	}
}

func TestNoFaultCasesDrawNoLag(t *testing.T) {
	for seed := uint64(1); seed <= 50; seed++ {
		c := compare.Case{Params: drawParams(seed, false)}
		if l, _ := c.Param(paramLagR2); l != 0 {
			t.Fatal("a no-fault case drew a lag")
		}
		if got, _ := c.Param(paramRead + strconv.Itoa(1)); got == 0 {
			t.Fatal("a no-fault case has no first read target")
		}
	}
}

func TestUnansweredLastRefreshHasNoTime(t *testing.T) {
	w := sim.NewWorld(1, sim.Options{})
	if _, ok := lastAnswerTime(w, Outcome{}); ok {
		t.Fatal("an unanswered refresh has a time")
	}
	done := Outcome{Readings: [refreshes]Reading{shown(2), shown(2), shown(2)}}
	if ms, ok := lastAnswerTime(w, done); ok || ms != 0 {
		t.Fatalf("a refresh with no mark has a time: %d %v", ms, ok)
	}
	c := (pattern{}).Comparison().Cases[0]
	cfg := caseConfig(c, true)
	rw := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c)})
	out := Run(rw, rw, rw.Log, cfg)
	rw.Run(runUntilMs)
	if _, ok := lastAnswerTime(rw, *out); !ok {
		t.Fatal("a real run has a last-answer time")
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

func TestMemoryIsCorrectInEveryCaseAndPlainReadsFailSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the remembering arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("plain refreshes never went backwards, so the comparison teaches nothing")
	}
	if wo.Fault.Correct == 0 {
		t.Error("plain refreshes went backwards in every fault case: the cases are rigged")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("the remembering arm answered %d of %d refreshes", w.All.Acked, w.All.Attempted)
	}
}

func TestMemoryCostsMessagesOnlyWhenACopyIsBehind(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Arms.With.NoFault.Metrics[0].Max != r.Arms.Without.NoFault.Metrics[0].Max {
		t.Error("with nothing lagging, remembering should add no messages")
	}
	if r.Arms.With.Fault.Metrics[0].Max <= r.Arms.Without.Fault.Metrics[0].Max {
		t.Error("remembering never cost a message")
	}
}
