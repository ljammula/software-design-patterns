package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 4001
	keysPerCase    = 36

	firstCrashMax     = 70  // the first crash stops disk operation 1 to 70 (both ends included)
	secondCrashPerK   = 500 // per thousand: a second crash, so 0.5
	secondCrashMaxGap = 30  // the second crash comes 1 to 30 operations after the first (both included)
	tornPerThousand   = 500 // per thousand: a crash tears the last unsynced page it keeps, so 0.5
)

// Param names: the numbers of the disk operations a crash stops (1 is the first operation; 0 means none),
// and whether a crash tears the last page that survives it (1 yes).
const (
	paramCrashOp  = "crash_at_disk_op"
	paramSecondOp = "second_crash_at_disk_op"
	paramTorn     = "torn_page"
)

// progress counts the keys the client got an acknowledgement for, out of the keys it sent, so an arm
// that stops serving after damage shows up.
func progress(o Outcome) int64 { return int64(len(o.Acked)) }

// Comparison is a write-ahead log against pages written in place, over crashes at drawn disk operations.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "pages written in place, one sync per key",
		With:    "write-ahead log, synced before the pages change",
		Distribution: "Each fault case crashes the database " +
			"at a uniform disk operation from the 1st to the 70th; " +
			"with probability 0.5 it crashes a second time 1 to 30 operations later; " +
			"and with probability 0.5 the last unsynced page " +
			"to survive each crash is torn, written only in its first half. " +
			"Unsynced writes survive a crash one by one, each with probability 0.5. " +
			"The ten no-fault cases never crash.",
		Metrics: []compare.Metric{
			{Name: "disk_bytes_written", Unit: "bytes", Better: "lower"},
			{Name: "syncs", Unit: "syncs", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("w%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws every number from the case's own faults stream, in a fixed order.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	first := r.Between(1, firstCrashMax)
	again := r.PerThousand(secondCrashPerK)
	gap := r.Between(1, secondCrashMaxGap)
	torn := r.PerThousand(tornPerThousand)
	if !fault {
		return []compare.Param{{Name: paramCrashOp}, {Name: paramSecondOp}, {Name: paramTorn}}
	}
	second := int64(0)
	if again {
		second = first + gap
	}
	return []compare.Param{{Name: paramCrashOp, Value: first}, {Name: paramSecondOp, Value: second}, {Name: paramTorn, Value: flag(torn)}}
}

func flag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// caseCrashes is the list of operation counts to crash after, as Scenario takes them.
func caseCrashes(c compare.Case) []int64 {
	var out []int64
	for _, name := range []string{paramCrashOp, paramSecondOp} {
		if op, _ := c.Param(name); op > 0 {
			out = append(out, op-1)
		}
	}
	return out
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	var faults []sim.Fault
	for _, n := range caseCrashes(c) {
		faults = append(faults, sim.CrashAfter(dbNode, n))
	}
	w := sim.NewWorld(c.Seed, sim.Options{Faults: faults, TornPages: isTorn(c), MaxEvents: maxEvents})
	keys := Keys(w.Stream("workload"), keysPerCase)
	out := Run(w, w, w.Log, w.Disk(dbNode), w.Metrics, w.Disk(dbNode), Config{Log: with, Keys: keys})
	w.Run(runUntilMs)
	return armOf(*out, w)
}

// armOf turns a finished run into the arm. An audit that did not run is an error, not a violation.
func armOf(out Outcome, w *sim.World) compare.Arm {
	arm := compare.Arm{
		Correct:   Correct(out),
		Acked:     progress(out),
		Attempted: keysPerCase,
		Values:    []int64{out.BytesWritten, out.Syncs},
		Events:    w.Processed(),
	}
	switch {
	case w.Overflow():
		arm.Err = "event cap reached"
	case !out.Audited:
		arm.Err = "closing audit did not run"
	}
	return arm
}

func isTorn(c compare.Case) bool {
	v, _ := c.Param(paramTorn)
	return v == 1
}
