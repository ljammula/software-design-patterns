package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsAStaleRead(t *testing.T) {
	stale := Outcome{WriteAcked: true, ReadDone: true, Value: "off", Version: 1}
	if Correct(stale) {
		t.Fatal("a stale read after an acknowledged write was accepted")
	}
}

func TestCorrectAcceptsFreshNewerAndNotApplicable(t *testing.T) {
	ok := []struct {
		name string
		o    Outcome
	}{
		{"fresh", Outcome{WriteAcked: true, ReadDone: true, Version: 2}},
		{"newer", Outcome{WriteAcked: true, ReadDone: true, Version: 3}},
		{"write not acked", Outcome{ReadDone: true, Version: 1}},
		{"read not complete", Outcome{WriteAcked: true}},
		{"neither", Outcome{}},
	}
	for _, tc := range ok {
		if !Correct(tc.o) {
			t.Errorf("%s was rejected", tc.name)
		}
	}
}

func TestProgressCountsAcknowledgedOperations(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{WriteAcked: true}) != 1 || progress(Outcome{WriteAcked: true, ReadDone: true}) != 2 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "q01" || cs[39].ID != "q40" || cs[0].Seed != 1001 || cs[39].Seed != 1040 {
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

func TestEveryFaultCaseCarriesAFault(t *testing.T) {
	for _, c := range (pattern{}).Comparison().Cases {
		if c.Fault && len(caseFaults(c)) == 0 {
			t.Errorf("%s is a fault case with no fault", c.ID)
		}
	}
	// seeds whose own draws are all empty still get the late write
	forced := 0
	for seed := uint64(1); seed <= 200; seed++ {
		ps := drawParams(seed, true)
		if len(caseFaults(compare.Case{Params: ps})) == 0 {
			t.Fatalf("seed %d drew no fault", seed)
		}
		if paramValue(compare.Case{Params: ps}, paramCut) == 0 && paramValue(compare.Case{Params: ps}, paramSlow) == 0 &&
			paramValue(compare.Case{Params: ps}, paramLag) != 0 {
			forced++
		}
	}
	if forced == 0 {
		t.Error("no seed exercised the lag-only path")
	}
}

func TestUnfinishedReadAddsNoReadTime(t *testing.T) {
	w := sim.NewWorld(1, sim.Options{})
	if _, ok := readTime(w, Outcome{WriteAcked: true}); ok {
		t.Fatal("an unfinished read has a time")
	}
	// the framework leaves an absent value out of the spread
	spec := (pattern{}).Comparison()
	spec.Run = func(c compare.Case, with bool) compare.Arm {
		a := runCase(c, with)
		if c.ID == "q01" {
			a.Absent[1] = true
		}
		return a
	}
	r, err := compare.Results(spec)
	if err != nil {
		t.Fatal(err)
	}
	if n := r.Arms.With.All.Metrics[1].N; n != 39 {
		t.Fatalf("read-time values: %d, want 39", n)
	}
}

func TestReadDoneWithoutAMarkIsAbsentNotZero(t *testing.T) {
	w := sim.NewWorld(1, sim.Options{}) // empty log: no read_resolved mark
	ms, ok := readTime(w, Outcome{WriteAcked: true, ReadDone: true, Version: 2})
	if ok || ms != 0 {
		t.Fatalf("got %d, %v", ms, ok)
	}
	c := (pattern{}).Comparison().Cases[0]
	if _, ok := readTime(runWorld(c)); !ok {
		t.Fatal("a real run has a read time")
	}
}

// runWorld runs a case and returns its world and outcome.
func runWorld(c compare.Case) (*sim.World, Outcome) {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c)})
	out := Run(w, w, w.Log, Config{N: 3, W: 2, R: 2})
	w.Run(runUntilMs)
	return w, *out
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

func TestQuorumsAreCorrectMoreOftenThanSingleCopy(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct <= wo.All.Correct {
		t.Fatalf("with correct %d, without correct %d", w.All.Correct, wo.All.Correct)
	}
	if w.All.Correct != w.All.Cases {
		t.Errorf("the quorum arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
}

func TestSweepCoversNineCellsAndOverlapIsAlwaysCorrect(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if r.Sweep == nil || len(r.Sweep.Rows) != 9 {
		t.Fatalf("sweep %+v", r.Sweep)
	}
	for i, row := range r.Sweep.Rows {
		w, rd := int64(i/3+1), int64(i%3+1)
		if row.Values[0] != w || row.Values[1] != rd || row.Cases != faultCaseCount {
			t.Fatalf("row %d: %+v", i, row)
		}
		if w+rd > 3 && row.Correct != row.Cases {
			t.Errorf("W=%d R=%d overlaps but is correct in %d of %d", w, rd, row.Correct, row.Cases)
		}
	}
	first := r.Sweep.Rows[0]
	if first.Correct != r.Arms.Without.Fault.Correct {
		t.Errorf("W=1 R=1 is correct in %d, the without arm in %d", first.Correct, r.Arms.Without.Fault.Correct)
	}
	if first.Correct == first.Cases {
		t.Error("W=1 R=1 never failed, so the grid teaches nothing")
	}
}
