package main

import (
	"fmt"
	"strconv"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 1001
	runUntilMs     = 1000

	lagPerThousand  = 800
	cutPerThousand  = 600
	slowPerThousand = 500
)

// Param names: the replica number (1 to 3) a fault hits, or 0 when the fault is absent.
const (
	paramLag  = "lag_replica"
	paramCut  = "cut_replica"
	paramSlow = "slow_replica"
)

// Correct is the one invariant: a read that completes after an acknowledged write returns that
// write or a newer one. When the write was not acknowledged or the read did not complete, the
// guarantee does not apply and the outcome counts as correct.
func Correct(o Outcome) bool {
	if !o.WriteAcked || !o.ReadDone {
		return true
	}
	return o.Version >= 2
}

// progress counts the operations that finished, out of the two a case attempts, so an arm that
// passes by refusing to answer shows up.
func progress(o Outcome) int64 {
	n := int64(0)
	if o.WriteAcked {
		n++
	}
	if o.ReadDone {
		n++
	}
	return n
}

// Comparison is the quorum configuration against a single-copy write and read.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "N=3, W=1, R=1",
		With:    "N=3, W=2, R=2",
		Distribution: "Each fault case lets a write reach one random replica 400 to 500 ms late " +
			"with probability 0.84, cuts the reader off from a different random replica " +
			"with probability 0.6, and slows the reader's link to the third replica " +
			"by 20 to 30 ms with probability 0.5; " +
			"the 0.84 is 0.8 plus 0.2 x 0.4 x 0.5, " +
			"because a fault case that draws " +
			"none of the three gets the late write, " +
			"so there is at least one fault per fault case; " +
			"the ten no-fault cases have none of these.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_read", Unit: "ms", Better: "lower"},
		},
		Cases: drawCases(),
		Run:   runCase,
		Sweep: &compare.Sweep{
			Total:  3,
			Params: []compare.SweepParam{{Name: "W", Values: sweepCounts}, {Name: "R", Values: sweepCounts}},
			Run:    runSweepCell,
		},
	}
}

// sweepCounts are the write and read counts tried, each from one copy to all three.
var sweepCounts = []int64{1, 2, 3}

func runSweepCell(values []int64, c compare.Case) compare.Arm {
	return armWith(c, Config{N: 3, W: int(values[0]), R: int(values[1])}, 0)
}

// drawCases builds the 40 cases. Every draw comes from the case's own seed, in a fixed order.
func drawCases() []compare.Case {
	cases := make([]compare.Case, caseCount)
	for i := range cases {
		seed := uint64(firstSeed + i)
		fault := i < faultCaseCount
		cases[i] = compare.Case{ID: fmt.Sprintf("q%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	order := []int64{1, 2, 3}
	r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	lag, cut, slow := r.PerThousand(lagPerThousand), r.PerThousand(cutPerThousand), r.PerThousand(slowPerThousand)
	if fault && !lag && !cut && !slow {
		lag = true // a fault case always carries a fault
	}
	pick := func(on bool, replica int64) int64 {
		if fault && on {
			return replica
		}
		return 0
	}
	return []compare.Param{
		{Name: paramLag, Value: pick(lag, order[0])},
		{Name: paramCut, Value: pick(cut, order[1])},
		{Name: paramSlow, Value: pick(slow, order[2])},
	}
}

func paramValue(c compare.Case, name string) int64 {
	for _, p := range c.Params {
		if p.Name == name {
			return p.Value
		}
	}
	return 0
}

func replicaName(n int64) string { return "r" + strconv.FormatInt(n, 10) }

// caseFaults turns a case's drawn parameters into the same fault kinds the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	if n := paramValue(c, paramLag); n != 0 {
		fs = append(fs, sim.Delay("writer", replicaName(n), 0, runUntilMs, 400, 500))
	}
	if n := paramValue(c, paramCut); n != 0 {
		fs = append(fs, sim.Partition("reader", replicaName(n), 0, runUntilMs))
	}
	if n := paramValue(c, paramSlow); n != 0 {
		fs = append(fs,
			sim.Delay("reader", replicaName(n), 0, runUntilMs, 20, 30),
			sim.Delay(replicaName(n), "reader", 0, runUntilMs, 20, 30))
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := Config{N: 3, W: 1, R: 1}
	if with {
		cfg = Config{N: 3, W: 2, R: 2}
	}
	return armWith(c, cfg, maxEvents)
}

// armWith runs one case with the given configuration.
func armWith(c compare.Case, cfg Config, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	ms, read := readTime(w, *out)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: 2,
		Values:    []int64{w.Metrics.Get("messages"), ms},
		Absent:    []bool{false, !read},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// readTime is the time from the read's start to its completion. It reports false when there is
// no time: the read never completed, or it is marked done but the log has no read_resolved mark.
// Such a case shows in progress instead of adding a value.
func readTime(w *sim.World, o Outcome) (int64, bool) {
	if !o.ReadDone {
		return 0, false
	}
	for _, e := range w.Log.Events() {
		if e.Kind == sim.KindMark && e.Name == "read_resolved" {
			return e.At - readAtMs, true
		}
	}
	return 0, false
}
