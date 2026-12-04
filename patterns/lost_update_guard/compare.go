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

	helperCount     = 3
	updatesEach     = 3
	startMaxMs      = 700 // a fault case starts each helper at a uniform time from 0 to 700 ms
	calmGapMs       = 300 // a no-fault case starts the helpers this far apart, so their work never overlaps
	thinkLoMs       = 5
	thinkHiMs       = 20
	slowLoMs        = 5
	slowHiMs        = 30
	slowSpanMs      = 10
	slowPerThousand = 700
)

var helperNames = [helperCount]string{"ana", "ben", "cai"}

// Each helper adds its own number in every one of its updates.
var helperAdds = [helperCount]int64{3, 4, 5}

// Param names, one set per helper: when it starts, how long it waits between its read and its write, and
// the low end of the extra delay on its link to the board (0 when the link is normal).
func startParam(i int) string { return "start_" + helperNames[i] + "_ms" }
func thinkParam(i int) string { return "think_" + helperNames[i] + "_ms" }
func slowParam(i int) string  { return "slow_" + helperNames[i] + "_ms" }

// Correct is the one invariant: the board's final tally is the start plus every update it
// acknowledged, no more and no less.
func Correct(o Outcome) bool { return o.Final == o.Expected() }

// progress counts the updates the board acknowledged, out of the updates attempted, so an arm that
// stays correct by refusing everything shows up.
func progress(o Outcome) int64 { return int64(len(o.Acked)) }

// Comparison is a version-checked write with retry against an unconditional write, over helpers whose
// reads and writes overlap.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "the board stores every write",
		With:    "the board refuses a write made from an old version; the helper reads again",
		Distribution: "Three helpers each make three updates, adding 3, 4 and 5 pots. " +
			"Each fault case starts every helper at a uniform time from 0 to 700 ms, " +
			"makes each helper wait a uniform 5 to 20 ms " +
			"between its read and its write, " +
			"and, with probability 0.7 per helper, " +
			"adds 5 to 30 ms, plus up to 10 ms of jitter, " +
			"to its link to the board. " +
			"A case that draws no slow link gets one on the first helper, " +
			"so every fault case has at least one fault. " +
			"The ten no-fault cases start the helpers 300 ms apart " +
			"on normal links, so their work never overlaps.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "retries", Unit: "reads", Better: "lower"},
			{Name: "virtual_ms_to_last_ack", Unit: "ms", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("l%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws every number from the case's own faults stream, in a fixed order, for both groups.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	var starts, thinks, slows [helperCount]int64
	for i := range starts {
		starts[i] = r.Between(0, startMaxMs)
	}
	for i := range thinks {
		thinks[i] = r.Between(thinkLoMs, thinkHiMs)
	}
	anySlow := false
	for i := range slows {
		on := r.PerThousand(slowPerThousand)
		lo := r.Between(slowLoMs, slowHiMs)
		if on {
			slows[i], anySlow = lo, true
		}
	}
	if fault && !anySlow {
		slows[0] = r.Between(slowLoMs, slowHiMs) // a fault case always carries a fault
	}
	var ps []compare.Param
	for i := 0; i < helperCount; i++ {
		start, slow := starts[i], slows[i]
		if !fault {
			start, slow = int64(i)*calmGapMs, 0
		}
		ps = append(ps,
			compare.Param{Name: startParam(i), Value: start},
			compare.Param{Name: thinkParam(i), Value: thinks[i]},
			compare.Param{Name: slowParam(i), Value: slow})
	}
	return ps
}

func caseHelpers(c compare.Case) []Helper {
	hs := make([]Helper, helperCount)
	for i := range hs {
		start, _ := c.Param(startParam(i))
		think, _ := c.Param(thinkParam(i))
		adds := make([]int64, updatesEach)
		for j := range adds {
			adds[j] = helperAdds[i]
		}
		hs[i] = Helper{Name: helperNames[i], StartAt: start, ThinkMs: think, Adds: adds}
	}
	return hs
}

// caseFaults turns the drawn slow links into the same fault kind the example's network uses for delay.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	for i := 0; i < helperCount; i++ {
		if slow, _ := c.Param(slowParam(i)); slow > 0 {
			fs = append(fs, sim.Delay(helperNames[i], dbNode, 0, runUntilMs, slow, slow+slowSpanMs))
		}
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	out, w := outcomeFor(c, with, maxEvents)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: out.Attempted,
		Values:    []int64{w.Metrics.Get("messages"), out.Retries, out.DoneAt},
		Absent:    []bool{false, false, out.DoneAt == 0},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// outcomeFor runs one case in a simulated world and returns what the helpers and the store ended with.
func outcomeFor(c compare.Case, with bool, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, Config{Guard: with}, caseHelpers(c))
	w.Run(runUntilMs)
	return out, w
}
