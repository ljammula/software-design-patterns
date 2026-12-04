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
	firstSeed      = 11001
	claimCount     = 5
	bibCount       = 6
	burstMs        = 120 // a fault case's claims start 0 to 120 ms after the run begins
	quietGapMs     = 150
	lagLo          = 20
	lagHi          = 60
)

// Param names: the delay of the primary's updates to the replica (0 for the default 1 to 10 ms), then for claim i
// (1 to 5) when the runner asks and which bib it asks for.
const paramLag = "replica_lag_ms"

func paramAt(i int) string  { return fmt.Sprintf("claim%d_at_ms", i) }
func paramBib(i int) string { return fmt.Sprintf("claim%d_bib", i) }

// Correct is the one invariant: no bib is granted to more than one runner.
func Correct(o Outcome) bool { return len(o.DoublyGranted()) == 0 }

// bibsAsked is the number of different bibs the claims ask for, and bibsHeld the number that some runner was given.
func bibsAsked(cfg Config) int64 {
	var bibs []int
	for _, c := range cfg.Claims {
		if !slices.Contains(bibs, c.Bib) {
			bibs = append(bibs, c.Bib)
		}
	}
	return int64(len(bibs))
}

func bibsHeld(o Outcome) int64 {
	var bibs []int
	for _, a := range o.Granted() {
		if !slices.Contains(bibs, a.Bib) {
			bibs = append(bibs, a.Bib)
		}
	}
	return int64(len(bibs))
}

// Comparison is a check at a replica followed by a claim against a log that decides each claim in order.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "a runner checks a replica, then asks the primary to record its claim",
		With: "every claim goes to a log split by bib number and is " +
			"decided in log order",
		Distribution: "Every case has six runners, each asking for one of bibs 1 " +
			"to 4, drawn evenly. " +
			"In each fault case the runners ask at times drawn evenly from " +
			"0 to 39 ms, " +
			"and the primary's updates to the replica take a fixed time drawn " +
			"evenly from 20 to 60 ms, " +
			"so every fault case carries one delay fault. " +
			"Other messages take 1 to 10 ms. " +
			"A fault case in which no two runners ask for the same " +
			"bib at overlapping times cannot fail. " +
			"In the ten no-fault cases the runners ask 150 ms apart, in " +
			"turn, over the default delays.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_last_answer", Unit: "ms", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("u%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws a case's claims from the case's own seed, in a fixed order. A no-fault case draws the same
// numbers and then replaces the times and the lag, so the streams do not shift between the groups.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	lag := r.Between(lagLo, lagHi)
	ps := []compare.Param{}
	times, bibs := [claimCount]int64{}, [claimCount]int64{}
	for i := range times {
		times[i], bibs[i] = r.Between(0, burstMs), r.Between(1, bibCount)
	}
	if !fault {
		lag = 0
		for i := range times {
			times[i] = int64(i) * quietGapMs
		}
	}
	ps = append(ps, compare.Param{Name: paramLag, Value: lag})
	for i := range times {
		ps = append(ps, compare.Param{Name: paramAt(i + 1), Value: times[i]}, compare.Param{Name: paramBib(i + 1), Value: bibs[i]})
	}
	return ps
}

func param(c compare.Case, name string) int64 {
	v, _ := c.Param(name)
	return v
}

// caseOptions turns a case's drawn lag into the same fault the example uses.
func caseOptions(c compare.Case) sim.Options {
	if lag := param(c, paramLag); lag != 0 {
		return sim.Options{Faults: []sim.Fault{sim.Delay(primaryNode, replicaNode, 0, runUntilMs, lag, lag)}}
	}
	return sim.Options{}
}

func caseConfig(c compare.Case, with bool) Config {
	cfg := Config{Log: with}
	for i := 1; i <= claimCount; i++ {
		cfg.Claims = append(cfg.Claims, Claim{At: param(c, paramAt(i)), Bib: int(param(c, paramBib(i)))})
	}
	return cfg
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := caseConfig(c, with)
	opts := caseOptions(c)
	opts.MaxEvents = maxEvents
	out, w := Scenario(c.Seed, cfg, opts)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     bibsHeld(*out),
		Attempted: bibsAsked(cfg),
		Values:    []int64{w.Metrics.Get("messages"), out.DoneAt},
		Absent:    []bool{false, len(out.Answers) < len(cfg.Claims)},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
