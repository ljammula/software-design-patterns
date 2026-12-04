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

	splitLoMs         = 400
	splitHiMs         = 600
	healAfterLoMs     = 500
	healAfterHiMs     = 700
	writeAfterSplitLo = 350
	writeAfterSplitHi = 500
	lonePerThousand   = 400
	sidePerThousand   = 500
)

// Param names: which nodes are on the small side (a bit per node, n1 the lowest), when the network splits
// and heals (0 with no split), which side each client is on (1 for the small side) and when each sends.
const (
	paramMinority = "small_side_mask"
	paramSplit    = "split_at_ms"
	paramHeal     = "heal_at_ms"
	paramAOnSmall = "client_a_on_small_side"
	paramBOnSmall = "client_b_on_small_side"
	paramWriteA   = "write_a_at_ms"
	paramWriteB   = "write_b_at_ms"
)

// conflictSlot is the first slot at which two commits hold different values, or 0 when there is none.
func conflictSlot(o Outcome) int64 {
	first := map[int64]string{}
	for _, c := range o.Commits {
		if v, ok := first[c.Slot]; ok && v != c.Value {
			return c.Slot
		}
		first[c.Slot] = c.Value
	}
	return 0
}

// Correct is the one invariant: no two different values are committed at one log position.
func Correct(o Outcome) bool { return conflictSlot(o) == 0 }

// progress counts the clients told their value is committed, out of the clients that asked, so an arm
// that stays correct by committing nothing shows up.
func progress(o Outcome) int64 { return int64(len(o.Acks)) }

// Comparison is a cluster that elects by terms and majority votes against one where a node that hears no
// leader names itself leader.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "a silent node names itself leader",
		With:    "terms and majority votes",
		Distribution: "Each fault case splits the five nodes from a uniform 400 to 600 ms, " +
			"with probability 0.4 into one node and four, otherwise two and three, " +
			"the lone or paired nodes chosen at random, " +
			"and heals the split 500 to 700 ms later. " +
			"Each of the two clients is on the small side with probability 0.5 " +
			"and is cut off from the other side. " +
			"Each client first sends its value " +
			"a uniform 350 to 500 ms after the split begins, " +
			"and asks again every 100 ms. " +
			"The ten no-fault cases never split, and send at the same times.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_no_leader_reaching_majority", Unit: "ms", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("e%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws every number from the case's own faults stream, in a fixed order, for both groups.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	size := 2
	if r.PerThousand(lonePerThousand) {
		size = 1
	}
	order := []int{0, 1, 2, 3, 4}
	r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	mask := int64(0)
	for _, idx := range order[:size] {
		mask |= 1 << idx
	}
	split := r.Between(splitLoMs, splitHiMs)
	heal := split + r.Between(healAfterLoMs, healAfterHiMs)
	aSmall, bSmall := r.PerThousand(sidePerThousand), r.PerThousand(sidePerThousand)
	writeA := split + r.Between(writeAfterSplitLo, writeAfterSplitHi)
	writeB := split + r.Between(writeAfterSplitLo, writeAfterSplitHi)
	if !fault {
		split, heal = 0, 0
	}
	return []compare.Param{
		{Name: paramMinority, Value: mask}, {Name: paramSplit, Value: split}, {Name: paramHeal, Value: heal},
		{Name: paramAOnSmall, Value: flag(aSmall)}, {Name: paramBOnSmall, Value: flag(bSmall)},
		{Name: paramWriteA, Value: writeA}, {Name: paramWriteB, Value: writeB},
	}
}

func flag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// caseFaults turns a case's drawn parameters into the same split the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	split, _ := c.Param(paramSplit)
	if split == 0 {
		return nil
	}
	mask, _ := c.Param(paramMinority)
	heal, _ := c.Param(paramHeal)
	a, _ := c.Param(paramAOnSmall)
	b, _ := c.Param(paramBOnSmall)
	var small []string
	for i, name := range nodeNames {
		if mask&(1<<i) != 0 {
			small = append(small, name)
		}
	}
	return SplitFaults(small, a == 1, b == 1, split, heal)
}

func casePlan(c compare.Case) Plan {
	a, _ := c.Param(paramWriteA)
	b, _ := c.Param(paramWriteB)
	return Plan{WriteAt: []int64{a, b}}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	draw := func(stream string, lo, hi int64) int64 { return w.Stream("election-"+stream).Between(lo, hi) }
	out := Run(env{net: w, clock: w, mark: w.Log, rec: w.Log, draw: draw}, Config{Consensus: with}, casePlan(c))
	w.Run(runUntilMs)
	out.Finish(w.Now())
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: out.Attempted,
		Values:    []int64{w.Metrics.Get("messages"), out.NoLeaderMs},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
