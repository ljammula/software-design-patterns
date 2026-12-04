package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 7001
	intentCount    = 6

	crashPerThousand = 700
	dropPerThousand  = 700
)

// Param names: the intent (1 to 6) a logbook crash follows, and the intent whose answers are dropped, each 0 when
// absent; and the chance in a thousand that a reply in the drop window is lost.
const (
	paramCrash = "crash_intent"
	paramDrop  = "drop_intent"
	paramLoss  = "drop_per_thousand"
)

// Correct is the one invariant: the total on the disk equals the sum of the distinct intents.
func Correct(o Outcome) bool { return o.Final == o.Intended }

// Comparison is the stored request id against applying every request that arrives.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "the logbook adds every request it receives",
		With:    "request id stored in the same write as the total",
		Distribution: "Each case logs six amounts of 1 to 9 km, " +
			"one every 500 ms; the app resends after 80 ms, " +
			"up to ten times. " +
			"A fault case crashes the logbook for 100 ms, 15 " +
			"ms after a random intent's first send, " +
			"after it has stored that request and before it answers, with probability 0.79; " +
			"and drops each reply to a random intent's first 100 " +
			"ms with probability 0.5 or 1.0 (equally likely), " +
			"with probability 0.7; " +
			"the 0.79 is 0.7 plus 0.3 x 0.3, " +
			"because a fault case that draws neither gets the crash, " +
			"so there is at least one fault per fault case. " +
			"The ten no-fault cases have neither.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "request_ids_stored", Unit: "ids", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("i%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	crashAt, dropAt := 1+r.Below(intentCount), 1+r.Below(intentCount)
	loss := 500 * (1 + r.Below(2))
	crash, drop := r.PerThousand(crashPerThousand), r.PerThousand(dropPerThousand)
	if fault && !crash && !drop {
		crash = true // a fault case always carries a fault
	}
	pick := func(on bool, v int64) int64 {
		if fault && on {
			return v
		}
		return 0
	}
	return []compare.Param{
		{Name: paramCrash, Value: pick(crash, crashAt)},
		{Name: paramDrop, Value: pick(drop, dropAt)},
		{Name: paramLoss, Value: pick(drop, loss)},
	}
}

// intentsFor draws the six amounts from the case's workload stream.
func intentsFor(seed uint64) []int64 {
	r := sim.NewWorld(seed, sim.Options{}).Stream("workload")
	out := make([]int64, intentCount)
	for i := range out {
		out[i] = r.Between(1, 9)
	}
	return out
}

// caseFaults turns a case's drawn parameters into the example's fault kinds.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	if n, _ := c.Param(paramCrash); n != 0 {
		at := (n-1)*intentGapMs + 15
		fs = append(fs, sim.Crash(logbookNode, at, at+100))
	}
	if n, _ := c.Param(paramDrop); n != 0 {
		loss, _ := c.Param(paramLoss)
		fs = append(fs, sim.Drop(logbookNode, phoneNode, (n-1)*intentGapMs, (n-1)*intentGapMs+100, loss))
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := Config{Intents: intentsFor(c.Seed), Dedup: with}
	out, w := scenarioCapped(c.Seed, cfg, caseFaults(c), maxEvents)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     out.Acked,
		Attempted: int64(len(cfg.Intents)),
		Values:    []int64{w.Metrics.Get("messages"), out.Stored},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
