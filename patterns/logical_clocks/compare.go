package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 9001
	runUntilMs     = 1000

	skewedPerThousand = 700 // a fault case skews each tower's clock with this probability
	minSkewMs         = 1
	maxSkewMs         = 100
)

// Param names: how many ms the tower's clock runs ahead (negative: behind) of true time, or 0 for a true clock.
var paramNames = []string{"tower1_skew_ms", "tower2_skew_ms", "tower3_skew_ms"}

// Correct is the one invariant: each event in the rescue is caused by the one before it, so every earlier
// event must carry a smaller stamp than every later one. An outcome with fewer events than the rescue has steps
// is only judged on the events it has.
func Correct(o Outcome) bool {
	for i := range o.Events {
		for j := i + 1; j < len(o.Events); j++ {
			if o.Events[i].Stamp >= o.Events[j].Stamp {
				return false
			}
		}
	}
	return true
}

// progress counts the events recorded, out of the rescue's four.
func progress(o Outcome) int64 { return int64(len(o.Events)) }

// Comparison is Lamport counters against each tower's own clock.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "each tower stamps events with its own clock",
		With:    "each tower stamps events with a Lamport counter",
		Distribution: "In each fault case every tower's clock is off from true time with probability 0.7, " +
			"by a uniform 1 to 100 ms, ahead or behind with equal probability. " +
			"A case that draws no skewed tower, probability 0.027, skews tower-2 by its drawn amount, " +
			"so every fault case has at least one fault. " +
			"Radio messages take 1 to 10 ms. The ten no-fault cases have true clocks.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "bytes_sent", Unit: "bytes", Better: "lower"},
		},
		Cases: drawCases(),
		Run:   runCase,
	}
}

// drawCases builds the 40 cases. Every draw comes from the case's own seed, in a fixed order.
func drawCases() []compare.Case {
	cases := make([]compare.Case, caseCount)
	for i := range cases {
		seed := uint64(firstSeed + i)
		fault := i < faultCaseCount
		cases[i] = compare.Case{ID: fmt.Sprintf("c%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	skewed := make([]bool, len(paramNames))
	amount := make([]int64, len(paramNames))
	anySkewed := false
	for i := range paramNames {
		skewed[i] = r.PerThousand(skewedPerThousand)
		amount[i] = r.Between(minSkewMs, maxSkewMs)
		if r.PerThousand(500) {
			amount[i] = -amount[i]
		}
		anySkewed = anySkewed || skewed[i]
	}
	if fault && !anySkewed {
		skewed[1] = true // a fault case always carries a fault
	}
	params := make([]compare.Param, len(paramNames))
	for i, name := range paramNames {
		params[i] = compare.Param{Name: name}
		if fault && skewed[i] {
			params[i].Value = amount[i]
		}
	}
	return params
}

// caseFaults turns a case's drawn parameters into clock skews.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	for i, name := range paramNames {
		if ms, _ := c.Param(name); ms != 0 {
			fs = append(fs, sim.Skew(fmt.Sprintf("tower-%d", i+1), ms))
		}
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	out, w := Simulate(c.Seed, Config{Lamport: with}, caseFaults(c), runUntilMs, maxEvents)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: int64(len(steps)),
		Values:    []int64{w.Metrics.Get("messages"), w.Metrics.Get("bytes_sent")},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
