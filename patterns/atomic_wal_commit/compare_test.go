package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func audited(checks ...Check) Outcome { return Outcome{Audited: true, Checks: checks} }

func TestCorrectRejectsAPartialUpdate(t *testing.T) {
	for _, state := range [][3]int64{{3, 2, 2}, {2, 3, 2}, {2, 2, 3}} {
		if Correct(audited(Check{State: state})) {
			t.Errorf("%v was accepted", state)
		}
	}
}

func TestCorrectRejectsALookThatLostAnAcknowledgedScene(t *testing.T) {
	if Correct(audited(Check{State: [3]int64{1, 1, 1}, MaxAcked: 2})) {
		t.Fatal("whole records older than an acknowledged scene were accepted")
	}
}

func TestCorrectRejectsAPartialUpdateThatALaterLookHides(t *testing.T) {
	healed := audited(Check{Restart: true, State: [3]int64{3, 2, 2}}, Check{State: [3]int64{4, 4, 4}})
	if Correct(healed) {
		t.Fatal("a partial state after a restart was forgiven because the end looked whole")
	}
}

func TestCorrectAcceptsWholeScenesAtLeastAsNewAsTheAcknowledgedOnes(t *testing.T) {
	ok := audited(
		Check{Restart: true, State: [3]int64{2, 2, 2}, MaxAcked: 1},
		Check{State: [3]int64{3, 3, 3}, MaxAcked: 3},
	)
	if !Correct(ok) || !Correct(audited(Check{})) {
		t.Fatal("a whole, current state was rejected")
	}
}

func TestACloseLookThatNeverRanProvesNothing(t *testing.T) {
	if Correct(Outcome{Checks: []Check{{State: [3]int64{1, 1, 1}}}}) {
		t.Fatal("an unaudited run was accepted")
	}
}

func TestProgressCountsAcknowledgedScenes(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{Acked: []int64{1, 3}}) != 2 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "a01" || cs[39].ID != "a40" || cs[0].Seed != 12001 || cs[39].Seed != 12040 {
		t.Fatalf("cases: %d, first %+v", len(cs), cs[0])
	}
	faults := 0
	for _, c := range cs {
		if c.Fault {
			faults++
		} else if len(caseFaults(c)) != 0 {
			t.Errorf("%s is a no-fault case with crashes", c.ID)
		}
	}
	if faults != 30 {
		t.Fatalf("fault cases: %d", faults)
	}
}

func TestEveryFaultCaseCrashesAtLeastOnce(t *testing.T) {
	for _, c := range (pattern{}).Comparison().Cases {
		if c.Fault && len(caseFaults(c)) == 0 {
			t.Errorf("%s is a fault case with no crash", c.ID)
		}
	}
	seconds := 0
	for seed := uint64(1); seed <= 200; seed++ {
		fs := caseFaults(compare.Case{Params: drawParams(seed, true)})
		if len(fs) == 0 {
			t.Fatalf("seed %d drew no crash", seed)
		}
		if len(fs) == 2 {
			seconds++
			if fs[1].N <= fs[0].N {
				t.Errorf("seed %d: second crash at %d is not after the first at %d", seed, fs[1].N, fs[0].N)
			}
		}
	}
	if seconds == 0 || seconds == 200 {
		t.Errorf("second crash drawn in %d of 200 seeds", seconds)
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

func TestTheLogKeepsEveryLookWholeAndInPlaceWritesTearSome(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the logged arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases {
		t.Error("in-place writes never tore an update, so the comparison teaches nothing")
	}
	if wo.NoFault.Correct != wo.NoFault.Cases || w.NoFault.Correct != w.NoFault.Cases {
		t.Error("an arm broke the invariant with no crash")
	}
	if w.NoFault.Acked != w.NoFault.Attempted {
		t.Errorf("the logged arm acknowledged %d of %d scenes with no crash", w.NoFault.Acked, w.NoFault.Attempted)
	}
}

func TestTheLogCostsMoreBytesWritten(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	if w, wo := r.Arms.With.NoFault.Metrics[0], r.Arms.Without.NoFault.Metrics[0]; w.Name != "disk_bytes_written" || w.Median <= wo.Median {
		t.Fatalf("bytes written: with %d, without %d", w.Median, wo.Median)
	}
}
