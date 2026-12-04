package main

import (
	"fmt"
	"slices"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 7001
	requests       = 300
	serviceMs      = 10
	deadlineMs     = 250
	shedBound      = 15 // 15 x 10 ms of queue plus up to 20 ms of network is under the deadline
	runUntilMs     = 20000

	overloadGapLo = 2 // fault cases: mean gap between requests, in ms, drawn from this range
	overloadGapHi = 8
	calmGapLo     = 13 // no-fault cases: mean gap, in ms
	calmGapHi     = 20
)

// Param name: the mean ms between two requests; the server needs 10 ms for one.
const paramMeanGap = "mean_gap_ms"

// boundSweep are the queue bounds the sweep tries; 23 is the largest bound the deadline allows in the worst case.
var boundSweep = []int64{5, 15, 25, 40}

// Correct is the one invariant: every request the server accepted was answered within the deadline. A request
// the server turned away is not accepted, and the guarantee does not cover it.
func Correct(o Outcome) bool {
	return o.Late == 0 && o.InTime == o.Sent-o.Rejected
}

// Comparison is a server that queues every request against one that turns a request away at a queue bound.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "queue every request",
		With:    "turn a request away when 15 are already queued",
		Distribution: "Each case sends 300 requests to a server that needs 10 ms for one, " +
			"and a request not answered within 250 ms is useless. " +
			"The gap before each request is drawn evenly " +
			"from 1 ms to twice a mean gap. " +
			"A fault case is an overload: its mean gap " +
			"is drawn evenly from 2 to 8 ms, " +
			"so requests come 1.25 to 5 times faster " +
			"than the server can serve them. " +
			"A no-fault case draws its mean gap evenly from 13 to 20 ms, " +
			"so the server is busy about half to three quarters of the time. " +
			"The ten no-fault cases are the first ten of 40 after the 30 overload cases.",
		Metrics: []compare.Metric{
			{Name: "served_in_time", Unit: "requests", Better: "higher"},
			{Name: "median_reply_ms", Unit: "ms", Better: "lower"},
			{Name: "late_replies", Unit: "requests", Better: "lower"},
			{Name: "turned_away", Unit: "requests", Better: "lower"},
		},
		Cases: drawCases(),
		Run:   runCase,
		Sweep: &compare.Sweep{
			Params: []compare.SweepParam{{Name: "queue_bound", Values: boundSweep}},
			Run:    runSweepCell,
		},
	}
}

func runSweepCell(values []int64, c compare.Case) compare.Arm {
	cfg := configFor(c, true)
	cfg.Bound = int(values[0])
	return armWith(c, cfg, 0)
}

// drawCases builds the 40 cases: 30 overload cases, then 10 calm ones. Every draw comes from the case's own seed.
func drawCases() []compare.Case {
	cases := make([]compare.Case, caseCount)
	for i := range cases {
		seed := uint64(firstSeed + i)
		fault := i < faultCaseCount
		cases[i] = compare.Case{ID: fmt.Sprintf("l%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	lo, hi := int64(calmGapLo), int64(calmGapHi)
	if fault {
		lo, hi = overloadGapLo, overloadGapHi
	}
	return []compare.Param{{Name: paramMeanGap, Value: r.Between(lo, hi)}}
}

// gapsFor draws the wait before each request from the case's own seed: evenly from 1 ms to twice the mean, less 1.
func gapsFor(seed uint64, mean int64) []int64 {
	r := sim.NewWorld(seed, sim.Options{}).Stream("workload")
	gaps := make([]int64, requests)
	for i := range gaps {
		gaps[i] = r.Between(1, 2*mean-1)
	}
	return gaps
}

func configFor(c compare.Case, shed bool) Config {
	mean, _ := c.Param(paramMeanGap)
	return Config{Shed: shed, Bound: shedBound, ServiceMs: serviceMs, DeadlineMs: deadlineMs, Gaps: gapsFor(c.Seed, mean)}
}

func runCase(c compare.Case, with bool) compare.Arm { return armWith(c, configFor(c, with), 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	return armWith(c, configFor(c, with), maxEvents)
}

// armWith runs one case with the given configuration.
func armWith(c compare.Case, cfg Config, maxEvents int64) compare.Arm {
	out, w := Scenario(c.Seed, cfg, runUntilMs, maxEvents)
	median, answered := medianOf(out.Latencies)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     int64(out.InTime),
		Attempted: int64(len(cfg.Gaps)),
		Values:    []int64{int64(out.InTime), median, int64(out.Late), int64(out.Rejected)},
		Absent:    []bool{false, !answered, false, false},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// medianOf is the lower median of the values, and false when there are none.
func medianOf(values []int64) (int64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return sorted[(len(sorted)-1)/2], true
}
