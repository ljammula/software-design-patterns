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

	firstCountLoMs = 10
	firstCountHiMs = 40
	gapLoMs        = 50
	gapHiMs        = 70
	slowLoMs       = 15
	slowHiMs       = 60
	slowJitterMs   = 5
	moveCount      = 3
	moveTins       = 10
	faultMoveLoMs  = 5
	faultMoveHiMs  = 130
	calmMoveLoMs   = 160
	calmMoveHiMs   = 250
)

// Param names: the two count start times, how slow the database's replies are (0 when normal), and the
// three move times.
const (
	paramCount1 = "count1_at_ms"
	paramCount2 = "count2_at_ms"
	paramSlow   = "slow_ms"
)

var moveParams = [moveCount]string{"move1_at_ms", "move2_at_ms", "move3_at_ms"}

// Correct is the one invariant: every count's pair of readings equals the pair the shops held after some
// commit. Comparing the pair, not only the total, catches readings that mix two moments even when their
// total happens to match one. A count that never finished is not correct.
func Correct(o Outcome) bool {
	for _, c := range o.Counts {
		if !c.Done || !slices.Contains(o.Pairs, c.Pair()) {
			return false
		}
	}
	return true
}

// progress counts the finished counts, out of the counts started, so an arm that stays correct by
// finishing nothing shows up.
func progress(o Outcome) int64 {
	n := int64(0)
	for _, c := range o.Counts {
		if c.Done {
			n++
		}
	}
	return n
}

// Comparison is a count that reads from a snapshot against a count that reads the latest value twice.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "each read sees the latest commit",
		With:    "each count reads from a snapshot",
		Distribution: "Each fault case slows the database's replies to the auditor " +
			"by a uniform 15 to 60 ms, plus up to 5 ms of jitter, " +
			"starts one count at a uniform 10 to 40 ms " +
			"and a second 50 to 70 ms later, " +
			"and sends three moves of 10 tins, " +
			"each at a uniform time from 5 to 130 ms. " +
			"The ten no-fault cases keep the normal link and the same two counts, " +
			"and send each move at a uniform time " +
			"from 160 to 250 ms, after both counts have ended.",
		Metrics: []compare.Metric{
			{Name: "peak_versions_stored", Unit: "versions", Better: "lower"},
			{Name: "versions_collected", Unit: "versions", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("n%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws every number from the case's own faults stream, in a fixed order, for both groups.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	count1 := r.Between(firstCountLoMs, firstCountHiMs)
	count2 := count1 + r.Between(gapLoMs, gapHiMs)
	slow := r.Between(slowLoMs, slowHiMs)
	lo, hi := int64(calmMoveLoMs), int64(calmMoveHiMs)
	if fault {
		lo, hi = faultMoveLoMs, faultMoveHiMs
	} else {
		slow = 0
	}
	ps := []compare.Param{{Name: paramCount1, Value: count1}, {Name: paramCount2, Value: count2}, {Name: paramSlow, Value: slow}}
	for _, name := range moveParams {
		ps = append(ps, compare.Param{Name: name, Value: r.Between(lo, hi)})
	}
	return ps
}

// casePlan is the work a case runs: two counts and three moves of 10 tins that alternate direction.
func casePlan(c compare.Case) Plan {
	c1, _ := c.Param(paramCount1)
	c2, _ := c.Param(paramCount2)
	plan := Plan{CountAt: []int64{c1, c2}}
	for i, name := range moveParams {
		at, _ := c.Param(name)
		from, to := northShop, southShop
		if i%2 == 1 {
			from, to = southShop, northShop
		}
		plan.Moves = append(plan.Moves, Move{At: at, From: from, To: to, N: moveTins})
	}
	return plan
}

// caseFaults is the slow reply link a fault case draws, the same fault kind the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	slow, _ := c.Param(paramSlow)
	if slow == 0 {
		return nil
	}
	return []sim.Fault{sim.Delay(dbNode, auditorNode, 0, runUntilMs, slow, slow+slowJitterMs)}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, Config{Snapshots: with}, casePlan(c))
	w.Run(runUntilMs)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: int64(len(out.Counts)),
		Values:    []int64{out.PeakVersions, out.Collected},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
