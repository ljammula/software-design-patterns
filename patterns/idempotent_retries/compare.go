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
	runUntilMs     = 1000

	lossyPerThousand = 700 // a fault case makes each zone's answer link lossy with this probability
)

// lossLevels are the per-thousand chances that one answer is lost on a lossy link.
var lossLevels = []int64{500, 750, 1000}

// Param names: the per-thousand chance that zone 1, 2 or 3 loses an answer, or 0 for a clean link.
var paramNames = []string{"zone1_answer_loss", "zone2_answer_loss", "zone3_answer_loss"}

// Correct is the one invariant: a zone that made the change k times, for any k, ends where it would after making
// it once, and a zone that never made it stays where it started.
func Correct(o Outcome) bool {
	for _, z := range o.Zones {
		want := z.Target
		if z.Applied == 0 {
			want = z.Before
		}
		if z.Value != want {
			return false
		}
	}
	return true
}

// progress counts the zones the phone heard back from, out of the three it tried.
func progress(o Outcome) int64 {
	n := int64(0)
	for _, z := range o.Zones {
		if z.Acked {
			n++
		}
	}
	return n
}

// Comparison is a request that says where to end up against one that says how far to move.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "each request says: add 5 minutes",
		With:    "each request says: set the time to the planned total",
		Distribution: "In each fault case every zone's answer link is lossy with probability 0.7, " +
			"and a lossy link loses each answer with probability 0.5, 0.75 or 1, chosen evenly. " +
			"A case that draws no lossy zone, probability 0.027, makes zone 1's link lossy, " +
			"so every fault case has at least one fault. " +
			"Requests are never lost. The phone sends again 60 ms after each " +
			"send, up to four sends. " +
			"The ten no-fault cases have no loss.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_finish", Unit: "ms", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("r%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	lossy := make([]bool, len(paramNames))
	level := make([]int64, len(paramNames))
	anyLossy := false
	for i := range paramNames {
		lossy[i] = r.PerThousand(lossyPerThousand)
		level[i] = lossLevels[r.Pick(len(lossLevels))]
		anyLossy = anyLossy || lossy[i]
	}
	if fault && !anyLossy {
		lossy[0] = true // a fault case always carries a fault
	}
	params := make([]compare.Param, len(paramNames))
	for i, name := range paramNames {
		params[i] = compare.Param{Name: name}
		if fault && lossy[i] {
			params[i].Value = level[i]
		}
	}
	return params
}

// caseFaults turns a case's drawn parameters into answer-loss faults on the zones' links to the phone.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	for i, name := range paramNames {
		if p, _ := c.Param(name); p != 0 {
			fs = append(fs, sim.Drop("zone-"+fmt.Sprint(i+1), phone, 0, runUntilMs, p))
		}
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	out, w := Simulate(c.Seed, Config{Absolute: with}, caseFaults(c), runUntilMs, maxEvents)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: int64(len(out.Zones)),
		Values:    []int64{w.Metrics.Get("messages"), out.DoneAt},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
