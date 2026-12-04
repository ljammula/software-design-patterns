package main

import (
	"testing"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

func TestCorrectRejectsTwoValuesAtOneSlot(t *testing.T) {
	o := Outcome{Commits: []Commit{{Slot: 1, Value: "red", By: "n1"}, {Slot: 2, Value: "blue", By: "n1"}, {Slot: 1, Value: "blue", By: "n3"}}}
	if Correct(o) || conflictSlot(o) != 1 {
		t.Fatalf("conflict at slot %d was accepted", conflictSlot(o))
	}
}

func TestCorrectRejectsAValueAgainstANoOp(t *testing.T) {
	o := Outcome{Commits: []Commit{{Slot: 1, Value: "", By: "n1"}, {Slot: 1, Value: "red", By: "n3"}}}
	if Correct(o) {
		t.Fatal("a value and a no-op at one slot were accepted")
	}
}

func TestCorrectAcceptsTheSameValueCommittedTwiceAndNoCommits(t *testing.T) {
	again := Outcome{Commits: []Commit{{Slot: 3, Value: "blue", By: "n3"}, {Slot: 3, Value: "blue", By: "n4"}}}
	if !Correct(again) || !Correct(Outcome{}) {
		t.Fatal("a repeated commit of one value, or no commits, was rejected")
	}
}

func TestProgressCountsClientsTold(t *testing.T) {
	if progress(Outcome{}) != 0 || progress(Outcome{Acks: []Ack{{Client: "client-a"}, {Client: "client-b"}}}) != 2 {
		t.Fatal("progress miscounts")
	}
}

func TestCasesAreStableAndNamed(t *testing.T) {
	cs := pattern{}.Comparison().Cases
	if len(cs) != 40 || cs[0].ID != "e01" || cs[39].ID != "e40" || cs[0].Seed != 9001 {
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

func TestEverySplitIsOneOrTwoNodesAgainstTheRestAndEachClientIsCut(t *testing.T) {
	lone := 0
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Fault: true, Params: drawParams(seed, true)}
		mask, _ := c.Param(paramMinority)
		size := 0
		for i := range nodeNames {
			if mask&(1<<i) != 0 {
				size++
			}
		}
		if size != 1 && size != 2 {
			t.Fatalf("seed %d: %d nodes on the small side", seed, size)
		}
		if size == 1 {
			lone++
		}
		split, _ := c.Param(paramSplit)
		heal, _ := c.Param(paramHeal)
		wa, _ := c.Param(paramWriteA)
		if split < splitLoMs || split > splitHiMs || heal-split < healAfterLoMs || heal-split > healAfterHiMs || wa < split+writeAfterSplitLo {
			t.Fatalf("seed %d: split %d heal %d write %d", seed, split, heal, wa)
		}
		want := size * (5 - size) // links between the sides, before the client links
		if len(caseFaults(c)) < want+2 {
			t.Fatalf("seed %d: %d faults, want at least %d", seed, len(caseFaults(c)), want+2)
		}
	}
	if lone < 50 || lone > 110 {
		t.Fatalf("%d of 200 splits had one node alone, expected about 40 percent", lone)
	}
}

func TestEventCapMakesTheArmAnError(t *testing.T) {
	c := (pattern{}).Comparison().Cases[0]
	capped := armFor(c, true, 50)
	if capped.Err == "" || capped.Events != 50 {
		t.Fatalf("%+v", capped)
	}
	if free := armFor(c, true, 0); free.Err != "" || free.Events <= 50 {
		t.Fatalf("%+v", free)
	}
}

func TestNoSplitNeverCommitsTwoValuesInEitherDesign(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		c := compare.Case{Seed: seed, Params: drawParams(seed, false)}
		for _, with := range []bool{false, true} {
			if arm := armFor(c, with, 0); !arm.Correct || arm.Err != "" {
				t.Fatalf("seed %d with=%v: %+v", seed, with, arm)
			}
		}
	}
}

func TestMajorityVotesKeepOneValuePerSlotAndTheNamedLeaderDesignDoesNot(t *testing.T) {
	r, err := compare.Results(pattern{}.Comparison())
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With, r.Arms.Without
	if w.All.Correct != w.All.Cases {
		t.Errorf("the voting arm committed two values at one slot in %d cases", w.All.Cases-w.All.Correct)
	}
	if wo.Fault.Correct == wo.Fault.Cases || wo.Fault.Correct == 0 {
		t.Errorf("self-named arm correct in %d of %d fault cases, want some of each", wo.Fault.Correct, wo.Fault.Cases)
	}
	if w.NoFault.Correct != w.NoFault.Cases || wo.NoFault.Correct != wo.NoFault.Cases {
		t.Error("an arm was incorrect with no fault")
	}
	if w.All.Acked != w.All.Attempted {
		t.Errorf("the voting arm told %d of %d clients their value was committed", w.All.Acked, w.All.Attempted)
	}
}
