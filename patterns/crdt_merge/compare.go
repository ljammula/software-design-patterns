package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 5001
	runUntilMs     = 1800

	batches        = 6
	firstBatchMs   = 100
	batchGapMs     = 120
	gossipEveryMs  = 50
	gossipUntilMs  = 1400
	reportAtMs     = 1700
	minTins        = 1
	maxTins        = 9
	cutPerThousand = 700
	slowPerThousan = 500
	cutStartLoMs   = 100
	cutStartHiMs   = 500
	cutLenLoMs     = 150
	cutLenHiMs     = 500
	slowLoMs       = 150
	slowHiMs       = 300
	slowSpreadMs   = 20
)

// Param names: the point (1 to 3) that is cut off from the other two, when the cut starts and how long it lasts
// (all 0 when there is no cut), and the ring link (1 for r1 to r2, 2 for r2 to r3, 3 for r3 to r1) that is slow, with
// its delay in ms (both 0 when no link is slow).
const (
	paramCutPoint = "cut_point"
	paramCutAt    = "cut_start_ms"
	paramCutFor   = "cut_length_ms"
	paramSlowLink = "slow_link"
	paramSlowMs   = "slow_link_ms"
)

// Correct is the one invariant: once the points have passed their state round for long enough, every point reports
// the total of all tins handed in, whatever order the news arrived in.
func Correct(o Outcome) bool { return o.AllReport() }

// Comparison is a count per point against one number that takes the larger.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "one number per point, the larger kept on a merge",
		With:    "one count per point, the larger of each kept on a merge",
		Distribution: "Every case hands in six batches of 1 to 9 tins, " +
			"120 ms apart from 100 ms, each at a random point, " +
			"and the points pass state round a ring every 50 ms. " +
			"Each fault case cuts one random point off from the other two " +
			"for 150 to 500 ms starting at 100 to 500 ms with probability 0.85, " +
			"and slows one random ring link by 150 to 300 ms with probability 0.5; " +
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
		cases[i] = compare.Case{ID: fmt.Sprintf("c%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	cut, slow := r.PerThousand(cutPerThousand), r.PerThousand(slowPerThousan)
	point, at, length := 1+r.Below(int64(len(points))), r.Between(cutStartLoMs, cutStartHiMs), r.Between(cutLenLoMs, cutLenHiMs)
	link, ms := 1+r.Below(int64(len(points))), r.Between(slowLoMs, slowHiMs)
	if fault && !cut && !slow {
		cut = true // a fault case always carries a fault
	}
	pick := func(on bool, v int64) int64 {
		if fault && on {
			return v
		}
		return 0
	}
	return []compare.Param{
		{Name: paramCutPoint, Value: pick(cut, point)},
		{Name: paramCutAt, Value: pick(cut, at)},
		{Name: paramCutFor, Value: pick(cut, length)},
		{Name: paramSlowLink, Value: pick(slow, link)},
		{Name: paramSlowMs, Value: pick(slow, ms)},
	}
}

// batchesFor draws the six batches (the point and the tins) from the case's workload stream.
func batchesFor(seed uint64) []Inc {
	r := sim.NewWorld(seed, sim.Options{}).Stream("workload")
	out := make([]Inc, batches)
	for i := range out {
		out[i] = Inc{At: firstBatchMs + int64(i)*batchGapMs, Point: r.Pick(len(points)), Tins: r.Between(minTins, maxTins)}
	}
	return out
}

// caseFaults turns a case's drawn parameters into the example's fault kinds.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	if p, _ := c.Param(paramCutPoint); p != 0 {
		at, _ := c.Param(paramCutAt)
		length, _ := c.Param(paramCutFor)
		for i, other := range points {
			if int64(i) != p-1 {
				fs = append(fs, sim.Partition(points[p-1], other, at, at+length))
			}
		}
	}
	if l, _ := c.Param(paramSlowLink); l != 0 {
		ms, _ := c.Param(paramSlowMs)
		fs = append(fs, sim.Delay(points[l-1], points[int(l)%len(points)], 0, runUntilMs, ms, ms+slowSpreadMs))
	}
	return fs
}

func caseConfig(c compare.Case, perPoint bool) Config {
	return Config{
		Incs: batchesFor(c.Seed), GossipEveryMs: gossipEveryMs, GossipUntilMs: gossipUntilMs,
		ReportAtMs: reportAtMs, PerPoint: perPoint,
	}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, caseConfig(c, with))
	w.Run(runUntilMs)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     out.Applied, // a batch is accepted at its own point, cut off or not
		Attempted: batches,
		Values:    []int64{w.Metrics.Get("messages"), w.Metrics.Get("bytes_sent")},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
