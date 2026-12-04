package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 3001
	runUntilMs     = 1000

	pauseStartLoMs  = 10
	pauseStartHiMs  = 50
	longPerThousand = 750
	longLoMs        = 200
	longHiMs        = 450
	shortLoMs       = 20
	shortHiMs       = 60
)

// Param names: when editor-a's freeze starts and how long it lasts, both 0 when the case has no freeze.
const (
	paramPauseStart = "pause_start_ms"
	paramPauseLen   = "pause_ms"
)

// progress counts the writes that were applied, out of the two editors attempt, so an arm
// that stays correct by refusing everything shows up.
func progress(o Outcome) int64 { return int64(len(o.Applied)) }

// Comparison is a lease with fencing tokens against a lease alone, with one editor frozen.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "lease only",
		With:    "lease with fencing tokens",
		Distribution: "Each fault case freezes editor-a, the first holder, " +
			"from a uniform start of 10 to 50 ms for a length drawn as follows: " +
			"with probability 0.75 a uniform 200 to 450 ms, " +
			"longer than the 100 ms lease, " +
			"otherwise a uniform 20 to 60 ms. " +
			"A freeze that starts before editor-a's lease check, " +
			"or ends within the lease, does no harm. " +
			"The ten no-fault cases have no freeze.",
		Metrics: []compare.Metric{
			{Name: "writes_rejected", Unit: "writes", Better: "lower"},
			{Name: "extra_bytes_per_stored_record", Unit: "bytes", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("f%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws every number from the case's own faults stream, in a fixed order.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	start := r.Between(pauseStartLoMs, pauseStartHiMs)
	long := r.PerThousand(longPerThousand)
	length := r.Between(shortLoMs, shortHiMs)
	if long {
		length = r.Between(longLoMs, longHiMs)
	}
	if !fault {
		start, length = 0, 0
	}
	return []compare.Param{{Name: paramPauseStart, Value: start}, {Name: paramPauseLen, Value: length}}
}

// caseFaults turns a case's drawn parameters into the same pause fault the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	length, _ := c.Param(paramPauseLen)
	if length == 0 {
		return nil
	}
	start, _ := c.Param(paramPauseStart)
	return []sim.Fault{sim.Pause(firstHolder, start, start+length)}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, Config{Fence: with})
	w.Run(runUntilMs)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: 2,
		Values:    []int64{int64(out.Rejected), extraBytesPerRecord(*out)},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// extraBytesPerRecord is the token bytes stored beside each record the storage server kept.
func extraBytesPerRecord(o Outcome) int64 {
	if len(o.Applied) == 0 {
		return 0
	}
	return o.TokenBytes / int64(len(o.Applied))
}
