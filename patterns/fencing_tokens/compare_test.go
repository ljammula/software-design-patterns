package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

// ap is one applied write: holder, token, granted at, lease end, applied at.
func ap(holder string, token, grantedAt, leaseEnd, at int64) Applied {
	return Applied{Holder: holder, Token: token, GrantedAt: grantedAt, LeaseEnd: leaseEnd, At: at}
}

func TestCorrectRejectsAnExpiredHoldersWriteAfterANewerHoldersWrite(t *testing.T) {
	stale := Outcome{Applied: []Applied{ap("b", 2, 105, 205, 150), ap("a", 1, 5, 105, 335)}}
	if Correct(stale) {
		t.Fatal("an expired holder's write after a newer holder's was accepted")
	}
}

func TestCorrectCatchesALateWriteEvenWhenTheTokensAreInOrder(t *testing.T) {
	// A lock service that restarted and reused number 1: the tokens never go down, but a was granted
	// first, its lease ended at 105, and its write is applied at 335 after b's.
	reused := Outcome{Applied: []Applied{ap("b", 1, 105, 205, 150), ap("a", 1, 5, 105, 335)}}
	if Correct(reused) {
		t.Fatal("a write applied after its lease expired and after a newer holder's was accepted")
	}
}

func TestCorrectAcceptsOrderedLiveAndEmptyHistories(t *testing.T) {
	ok := []struct {
		name string
		o    Outcome
	}{
		{"ascending", Outcome{Applied: []Applied{ap("a", 1, 5, 105, 50), ap("b", 2, 105, 205, 150)}}},
		{"expired write but no newer holder's write first", Outcome{Applied: []Applied{ap("a", 1, 5, 105, 130), ap("b", 2, 105, 205, 150)}}},
		{"same holder twice", Outcome{Applied: []Applied{ap("a", 1, 5, 105, 40), ap("a", 1, 5, 105, 60)}}},
		{"newer write first but the older write was still in its lease", Outcome{Applied: []Applied{ap("b", 2, 5, 205, 50), ap("a", 1, 1, 105, 60)}}},
		{"one write", Outcome{Applied: []Applied{ap("b", 2, 105, 205, 150)}}},
		{"nothing applied", Outcome{}},
	}
	for _, tc := range ok {
		if !Correct(tc.o) {
			t.Errorf("%s was rejected", tc.name)
		}
	}
}

func TestProgressCountsAppliedWrites(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{Applied: []Applied{ap("a", 1, 0, 0, 0)}}) != 1 {
		t.Fatal("progress miscounts")
	}
}

func TestExtraBytesPerRecordIsZeroWithoutRecords(t *testing.T) {
	if extraBytesPerRecord(Outcome{}) != 0 {
		t.Fatal("no records, so no extra bytes")
	}
	o := Outcome{Applied: []Applied{ap("a", 1, 0, 0, 0), ap("b", 2, 0, 0, 0)}, TokenBytes: 16}
	if extraBytesPerRecord(o) != 8 {
		t.Fatalf("got %d", extraBytesPerRecord(o))
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "f01" || cs[39].ID != "f40" || cs[0].Seed != 3001 || cs[39].Seed != 3040 {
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

func TestEveryFaultCaseFreezesAndMostFreezesOutlastTheLease(t *testing.T) {
	long := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Fault: true, Params: drawParams(seed, true)}
		fs := caseFaults(c)
		if len(fs) != 1 || fs[0].Kind != sim.FaultPause || fs[0].A != firstHolder {
			t.Fatalf("seed %d: faults %+v", seed, fs)
		}
		if fs[0].T1-fs[0].T0 > leaseMs {
			long++
		}
	}
	if long < 130 || long > 170 {
		t.Fatalf("%d of 200 freezes outlast the lease, want about 150", long)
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

func TestFencingIsCorrectInEveryCaseAndLeaseAloneIsNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the fencing arm broke the invariant in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct >= wo.Fault.Cases {
		t.Error("the lease-only arm never failed, so the fault is not reaching it")
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked >= wo.All.Acked {
		t.Error("the fencing arm shows no refused writes in its progress")
	}
}
