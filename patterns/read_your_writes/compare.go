package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 2001
	runUntilMs     = 600

	lagPerThousand = 700
	lagLoMs        = 100
	lagHiMs        = 300
	lagSpreadMs    = 20
	gapLoMs        = 30
	gapHiMs        = 60
)

// Param names: the lag in ms before the leader's copy of the change reaches r2 and r3 (0 when the link is
// healthy), the copy the read goes to (1 leader, 2 r2, 3 r3) and the ms from the change to the reload.
const (
	paramLagR2 = "lag_r2_ms"
	paramLagR3 = "lag_r3_ms"
	paramRead  = "read_from"
	paramGap   = "reload_after_ms"
)

var readTargets = []string{leader, follower2, follower3}

// Correct is the one invariant: a read that completes after an acknowledged change returns that version or a
// newer one. When the change was not acknowledged or the read did not complete, the guarantee does not apply.
func Correct(o Outcome) bool {
	if !o.WriteAcked || !o.ReadDone {
		return true
	}
	return o.Version >= o.WrittenVersion
}

// progress counts the operations that finished, out of the two a case attempts.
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

// Comparison is a client that checks the answer against its own acknowledged version against one that does not.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "the read goes to whichever copy the balancer picks",
		With:    "the client refuses an answer below its own version and asks the leader",
		Distribution: "Every case changes the stop once and reloads 30 to 60 ms later; " +
			"the balancer picks the leader, r2 or r3 with equal chance. " +
			"Each fault case slows the leader's copy of the change " +
			"to r2 by 100 to 300 ms with probability 0.79 " +
			"and to r3 with probability 0.7; " +
			"the 0.79 is 0.7 plus 0.3 x 0.3, " +
			"because a fault case that draws neither slows r2, " +
			"so there is at least one fault per fault case; " +
			"the ten no-fault cases slow nothing.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_read", Unit: "ms", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("y%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	slow2, slow3 := r.PerThousand(lagPerThousand), r.PerThousand(lagPerThousand)
	lag2, lag3 := r.Between(lagLoMs, lagHiMs), r.Between(lagLoMs, lagHiMs)
	target, gap := 1+r.Below(int64(len(readTargets))), r.Between(gapLoMs, gapHiMs)
	if fault && !slow2 && !slow3 {
		slow2 = true // a fault case always carries a fault
	}
	pick := func(on bool, v int64) int64 {
		if fault && on {
			return v
		}
		return 0
	}
	return []compare.Param{
		{Name: paramLagR2, Value: pick(slow2, lag2)},
		{Name: paramLagR3, Value: pick(slow3, lag3)},
		{Name: paramRead, Value: target},
		{Name: paramGap, Value: gap},
	}
}

// caseFaults turns a case's drawn lags into the same delay fault the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	if ms, _ := c.Param(paramLagR2); ms != 0 {
		fs = append(fs, sim.Delay(leader, follower2, 0, runUntilMs, ms, ms+lagSpreadMs))
	}
	if ms, _ := c.Param(paramLagR3); ms != 0 {
		fs = append(fs, sim.Delay(leader, follower3, 0, runUntilMs, ms, ms+lagSpreadMs))
	}
	return fs
}

func caseConfig(c compare.Case, check bool) Config {
	target, _ := c.Param(paramRead)
	gap, _ := c.Param(paramGap)
	return Config{ReadFrom: readTargets[target-1], ReadAtMs: gap, CheckOwnWrite: check}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	cfg := caseConfig(c, with)
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	ms, read := readTime(w, *out, cfg.ReadAtMs)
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

// readTime is the time from the reload's start to its last answer. It reports false when there is no time:
// the read never completed, or it is marked done but the log has no read_resolved mark.
func readTime(w *sim.World, o Outcome, readAt int64) (int64, bool) {
	if !o.ReadDone {
		return 0, false
	}
	for _, e := range w.Log.Events() {
		if e.Kind == sim.KindMark && e.Name == "read_resolved" {
			return e.At - readAt, true
		}
	}
	return 0, false
}
