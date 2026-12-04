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
	firstSeed      = 4001
	runUntilMs     = 500

	cutPerThousand  = 700
	skewPerThousand = 500
	cousinLoMs      = 60
	cousinHiMs      = 150
	healLoMs        = 40
	healHiMs        = 220
	skewLoMs        = 20
	skewHiMs        = 400
)

// Param names: when the cousin edits, when the cut between the copies ends (0 when there is no cut), and how far
// r1's clock runs ahead of true time (0 when the clocks agree).
const (
	paramCousinAt = "cousin_edit_ms"
	paramHealAt   = "link_cut_until_ms"
	paramSkew     = "r1_clock_ahead_ms"
)

// edit is one acknowledged edit: its value, what the copy held when it took it, and whether it was acknowledged.
type edit struct {
	value string
	held  []string
	acked bool
}

// Correct is the one invariant: once the copies have settled, every acknowledged edit is either still held by both
// copies (as the entry or as one of several siblings the reader will be shown), or was replaced by a later edit
// whose writer had seen it. A lost edit with no sibling to show for it is the failure.
func Correct(o Outcome) bool {
	if !o.Settled {
		return false
	}
	edits := [2]edit{{auntMeal, o.AuntHeld, o.AuntAcked}, {cousinMeal, o.CousinHeld, o.CousinAcked}}
	for i, e := range edits {
		if !e.acked {
			continue
		}
		other := edits[1-i]
		replaced := other.acked && slices.Contains(other.held, e.value) && heldByBoth(o, other.value)
		if !heldByBoth(o, e.value) && !replaced {
			return false
		}
	}
	return true
}

func heldByBoth(o Outcome, value string) bool {
	return slices.Contains(o.Final[0], value) && slices.Contains(o.Final[1], value)
}

// progress counts the acknowledged edits, out of the two a case attempts.
func progress(o Outcome) int64 {
	n := int64(0)
	if o.AuntAcked {
		n++
	}
	if o.CousinAcked {
		n++
	}
	return n
}

// Comparison is version vectors against keeping the value with the later clock stamp.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "the later wall-clock stamp wins",
		With:    "version vectors keep edits that did not see each other",
		Distribution: "Every case has the aunt edit r1 at 0 ms " +
			"and the cousin edit r2 at 60 to 150 ms, " +
			"and the copies swap state every 50 ms. " +
			"Each fault case cuts the link between the copies " +
			"from 0 ms until 40 to 220 ms " +
			"with probability 0.85, and sets r1's clock 20 to 400 ms ahead with probability 0.5; " +
			"the 0.85 is 0.7 plus 0.3 x 0.5, " +
			"because a fault case that draws neither gets the cut, " +
			"so there is at least one fault per fault case; " +
			"the ten no-fault cases have neither.",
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
		cases[i] = compare.Case{ID: fmt.Sprintf("v%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	cousinAt := r.Between(cousinLoMs, cousinHiMs)
	cut, skewed := r.PerThousand(cutPerThousand), r.PerThousand(skewPerThousand)
	heal, skew := r.Between(healLoMs, healHiMs), r.Between(skewLoMs, skewHiMs)
	if fault && !cut && !skewed {
		cut = true // a fault case always carries a fault
	}
	pick := func(on bool, v int64) int64 {
		if fault && on {
			return v
		}
		return 0
	}
	return []compare.Param{
		{Name: paramCousinAt, Value: cousinAt},
		{Name: paramHealAt, Value: pick(cut, heal)},
		{Name: paramSkew, Value: pick(skewed, skew)},
	}
}

// caseFaults turns a case's drawn parameters into the same fault kinds the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	if until, _ := c.Param(paramHealAt); until != 0 {
		fs = append(fs, sim.Partition(copy1, copy2, 0, until))
	}
	if ms, _ := c.Param(paramSkew); ms != 0 {
		fs = append(fs, sim.Skew(copy1, ms))
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	at, _ := c.Param(paramCousinAt)
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, Config{VersionVectors: with, CousinAtMs: at})
	w.Run(runUntilMs)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: 2,
		Values:    []int64{w.Metrics.Get("messages"), w.Metrics.Get("bytes_sent")},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
