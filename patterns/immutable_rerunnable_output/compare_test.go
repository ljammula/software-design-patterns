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

func TestCorrectRejectsAMixedReadAndAMissingRead(t *testing.T) {
	whole := Read{Editions: []int64{2, 2, 2}}
	mixed := Read{Editions: []int64{2, 1, 1}}
	if !Correct(Outcome{Reads: []Read{whole, {Editions: []int64{1, 1, 1}}}}, 2) {
		t.Fatal("whole old and whole new reads were rejected")
	}
	if Correct(Outcome{Reads: []Read{whole, mixed}}, 2) {
		t.Fatal("a mixed read was accepted")
	}
	if Correct(Outcome{Reads: []Read{whole}}, 2) {
		t.Fatal("a missing read was accepted")
	}
	if Correct(Outcome{}, 3) {
		t.Fatal("a run with no reads was accepted")
	}
}

func TestCasesAreStableAndNoFaultCasesHaveNoCrash(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "o01" || cs[39].ID != "o40" || cs[0].Seed != firstSeed {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		if c.Fault {
			faults++
			if len(caseFaults(c)) != 1 {
				t.Errorf("%s is a fault case without a crash", c.ID)
			}
		} else if len(caseFaults(c)) != 0 {
			t.Errorf("%s is a no-fault case with a crash", c.ID)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestDrawnTimesStayInsideTheirRanges(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Params: drawParams(seed, true)}
		at, down := param(c, paramCrashAt), param(c, paramDownFor)
		if at < crashLoMs || at > crashHiMs || down < downLoMs || down > downHiMs {
			t.Fatalf("seed %d: crash at %d, down for %d", seed, at, down)
		}
		prev := int64(0)
		for _, name := range readParams {
			r := param(c, name)
			if r < readLoMs || r > readHiMs || r < prev {
				t.Fatalf("seed %d: read times out of range or order: %v", seed, c.Params)
			}
			prev = r
		}
	}
}

func TestReadsNeverFallInsideANormalRun(t *testing.T) {
	// With no crash, the job is done before the first read can start.
	for seed := uint64(1); seed <= 200; seed++ {
		cfg := configFor(compare.Case{Params: drawParams(seed, false)}, false)
		out, _ := Scenario(seed, cfg, nil, 0)
		if !out.Published || out.PublishedAt >= readLoMs {
			t.Fatalf("seed %d: published at %d", seed, out.PublishedAt)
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

func TestNewFolderIsCorrectInEveryCaseAndInPlaceFailsSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the pointer arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("overwriting failed with no fault")
	}
	if wo.Fault.Correct == wo.Fault.Cases || wo.Fault.Correct == 0 {
		t.Errorf("overwriting was correct in %d of %d fault cases: the comparison shows nothing", wo.Fault.Correct, wo.Fault.Cases)
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("the pointer arm completed %d of %d reads", w.All.Acked, w.All.Attempted)
	}
}

func TestCrashStopsTheJobInTheSimulatedWorld(t *testing.T) {
	w := sim.NewWorld(1, sim.Options{Faults: exampleFaults()})
	Run(w, w, w.Log, exampleConfig(false))
	w.Run(runUntilMs)
	crashes := 0
	for _, e := range w.Log.Events() {
		if e.Kind == sim.KindCrash && e.Node == jobNode {
			crashes++
		}
	}
	if crashes != 1 {
		t.Fatalf("crashes of the job: %d", crashes)
	}
}
