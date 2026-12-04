package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 12001
	scenesPerCase  = 6

	firstCrashMax   = 30  // the first crash stops disk operation 1 to 31 (n drawn from 0 to 30)
	secondCrashPerK = 500 // per thousand: a second crash, so 0.5
	secondCrashGap  = 25  // the second crash comes 1 to 25 operations after the first (both included)
)

// Param names: the number of disk operations that succeed before a crash (crash_after; -1 means no crash),
// and the same for a second crash.
const (
	paramCrashAfter  = "crash_after_ops"
	paramSecondAfter = "second_crash_after_ops"
)

const noCrash = -1

// progress counts the scenes the operator got an acknowledgement for, out of the scenes it sent, so an arm
// that stays consistent by acknowledging nothing shows up.
func progress(o Outcome) int64 { return int64(len(o.Acked)) }

// Comparison is a write-ahead log with one commit record against in-place writes, over crashes at drawn
// disk operations.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "each record is written to its page and synced in turn",
		With:    "write-ahead log: log, sync, one commit record, sync, then the pages",
		Distribution: "Each fault case crashes the board after a uniform 0 to 30 disk operations, " +
			"and with probability 0.5 crashes it a second time " +
			"1 to 25 operations after the first. " +
			"Unsynced writes survive a crash one by one, each with probability 0.5. " +
			"The ten no-fault cases never crash.",
		Metrics: []compare.Metric{
			{Name: "disk_bytes_written", Unit: "bytes", Better: "lower"},
			{Name: "disk_syncs", Unit: "syncs", Better: "lower"},
		},
		Cases: drawCases(),
		Run:   runCase,
	}
}

func drawCases() []compare.Case {
	cases := make([]compare.Case, caseCount)
	for i := range cases {
		seed := uint64(firstSeed + i)
		fault := i < faultCaseCount
		cases[i] = compare.Case{ID: fmt.Sprintf("a%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws every number from the case's own faults stream, in a fixed order, for both groups.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	first := r.Between(0, firstCrashMax)
	again := r.PerThousand(secondCrashPerK)
	gap := r.Between(1, secondCrashGap)
	if !fault {
		return []compare.Param{{Name: paramCrashAfter, Value: noCrash}, {Name: paramSecondAfter, Value: noCrash}}
	}
	second := int64(noCrash)
	if again {
		second = first + gap
	}
	return []compare.Param{{Name: paramCrashAfter, Value: first}, {Name: paramSecondAfter, Value: second}}
}

// caseFaults turns the drawn operation counts into the crash_after faults the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	for _, name := range []string{paramCrashAfter, paramSecondAfter} {
		if n, _ := c.Param(name); n >= 0 {
			fs = append(fs, sim.CrashAfter(boardNode, n))
		}
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, w.Disk(boardNode), w.Disk(boardNode), Config{WAL: with}, Plan{Scenes: scenesPerCase})
	w.Run(runUntilMs)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: scenesPerCase,
		Values:    []int64{w.Metrics.Get("disk_bytes_written"), w.Metrics.Get("disk_syncs")},
		Events:    w.Processed(),
	}
	switch {
	case w.Overflow():
		arm.Err = "event cap reached"
	case !out.Audited:
		arm.Err = "closing look did not run"
	}
	return arm
}
