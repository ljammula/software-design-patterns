package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsAnAcknowledgedJobMissingFromTheLeader(t *testing.T) {
	if Correct(Outcome{Checked: true, Acked: []int64{1, 2}, Lost: []int64{2}}) {
		t.Fatal("a lost acknowledged job was accepted")
	}
}

func TestCorrectNeedsTheCheckToHaveRun(t *testing.T) {
	if Correct(Outcome{Acked: []int64{1}}) {
		t.Fatal("an unchecked outcome was accepted")
	}
	if !Correct(Outcome{Checked: true, Acked: []int64{1}, Lost: []int64{}}) {
		t.Fatal("a checked outcome with nothing lost was rejected")
	}
	if !Correct(Outcome{Checked: true}) {
		t.Fatal("a checked outcome with nothing acknowledged was rejected")
	}
}

func TestProgressCountsAcknowledgedJobs(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{Acked: []int64{1, 2, 4}}) != 3 {
		t.Fatal("progress miscounts")
	}
}

func TestMsPerWriteIsAbsentWithNoAcknowledgement(t *testing.T) {
	if _, ok := msPerWrite(Outcome{}); ok {
		t.Fatal("no acknowledgements still gave a latency")
	}
	if ms, ok := msPerWrite(Outcome{Acked: []int64{1, 2}, AckWaitMs: 25}); !ok || ms != 12 {
		t.Fatalf("got %d, %v", ms, ok)
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "s01" || cs[39].ID != "s40" || cs[0].Seed != 5001 {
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

func TestEveryFaultCaseCrashesTheMainDesk(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Fault: true, Params: drawParams(seed, true)}
		at, _ := c.Param(paramCrash)
		if at < crashLoMs || at > crashHiMs || len(caseFaults(c)) == 0 {
			t.Fatalf("seed %d: crash at %d, %d faults", seed, at, len(caseFaults(c)))
		}
	}
}

func TestDrawnLagsStayInTheirRange(t *testing.T) {
	late := 0
	for seed := uint64(1); seed <= 200; seed++ {
		for _, p := range drawParams(seed, true)[1:] {
			if p.Value != 0 && (p.Value < lagLoMs || p.Value > lagHiMs) {
				t.Fatalf("seed %d: %s = %d", seed, p.Name, p.Value)
			}
			if p.Value != 0 {
				late++
			}
		}
	}
	if late < 200 || late > 300 {
		t.Fatalf("%d of 400 lags drawn, expected about 60 percent", late)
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

func TestSafeguardsKeepEveryAcknowledgedJobAndTheNaiveArmLosesSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the safeguarded arm lost jobs in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases || wo.Fault.Correct == 0 {
		t.Errorf("naive arm correct in %d of %d fault cases: the comparison should show both outcomes", wo.Fault.Correct, wo.Fault.Cases)
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked == 0 || w.NoFault.Acked != w.NoFault.Attempted {
		t.Errorf("the safeguarded arm acknowledged %d of %d jobs", w.All.Acked, w.All.Attempted)
	}
}

func TestSafeguardsCostWaitingTime(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	with, without := r.Arms.With.NoFault.Metrics[0], r.Arms.Without.NoFault.Metrics[0]
	if with.Median <= without.Median {
		t.Errorf("median ms per write with %d, without %d: the safeguard should cost time", with.Median, without.Median)
	}
}
