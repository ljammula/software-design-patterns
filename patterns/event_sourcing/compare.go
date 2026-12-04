package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 1001
	runUntilMs     = 1000

	moveCount    = 12
	minLitres    = 20
	maxLitres    = 200
	minFixAfter  = 4
	maxFixAfter  = 10
	deployOffset = 10
)

// Param names: the bug the first release carries (0 none, 1 no cap, 2 halves big refills) and how many moves arrive
// before the fixed release deploys.
const (
	paramBug      = "bug"
	paramFixAfter = "fix_after"
)

// Correct is the one invariant: once the fixed release is deployed and the reader asks, the level it
// sees equals the level the fixed rules give for the moves the store received. A read that never
// completed is not correct.
func Correct(o Outcome) bool {
	return o.ReadDone && o.Level == Fold(BugNone, o.Delivered)
}

// Comparison is the in-place store against the event log, with a bug in the first release.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "level updated in place",
		With:    "event log, level rebuilt by replay",
		Distribution: "Every case draws twelve moves of 20 to 200 litres, " +
			"each a refill or a draw with equal probability, " +
			"and the fixed release deploys after 4 to 10 of " +
			"them, each count equally likely. " +
			"A fault case ships a buggy first release, a rule " +
			"that drops draws of 100 litres or more or one " +
			"that counts refills of 100 litres or more at half, " +
			"with equal probability; " +
			"the bug changes the level only when a move meets it before the fix. " +
			"The ten no-fault cases ship a correct first release.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "records_kept", Unit: "records", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("e%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	bug := int64(BugNone)
	kind := 1 + r.Below(2)
	if fault {
		bug = kind
	}
	fixAfter := r.Between(minFixAfter, maxFixAfter)
	return []compare.Param{{Name: paramBug, Value: bug}, {Name: paramFixAfter, Value: fixAfter}}
}

// drawMoves is the case's workload, drawn from its own stream so the faults do not shift it.
func drawMoves(seed uint64) []int64 {
	r := sim.NewWorld(seed, sim.Options{}).Stream("workload")
	moves := make([]int64, moveCount)
	for i := range moves {
		litres := r.Between(minLitres, maxLitres)
		if r.PerThousand(500) {
			litres = -litres
		}
		moves[i] = litres
	}
	return moves
}

func caseConfig(c compare.Case, keep bool) Config {
	bug, _ := c.Param(paramBug)
	fix, _ := c.Param(paramFixAfter)
	return Config{Keep: keep, Bug: Bug(bug), Moves: drawMoves(c.Seed), DeployAt: fix*moveEveryMs + deployOffset}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{MaxEvents: maxEvents})
	out := Run(w, w, w.Log, caseConfig(c, with))
	w.Run(runUntilMs)
	acked := int64(0)
	if out.ReadDone {
		acked = 1
	}
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     acked,
		Attempted: 1,
		Values:    []int64{w.Metrics.Get("messages"), out.Records},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
