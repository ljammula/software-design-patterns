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
	firstSeed      = 3001
	runUntilMs     = 600

	lagPerThousand = 700
	lagLoMs        = 20
	lagHiMs        = 200
	lagSpreadMs    = 10
)

// Param names: the lag in ms before the leader's copy of the new total reaches r2 and r3 (0 when the link is
// healthy), and the copy (1 leader, 2 r2, 3 r3) each of the three refreshes goes to.
const (
	paramLagR2 = "lag_r2_ms"
	paramLagR3 = "lag_r3_ms"
	paramRead  = "read_from_"
)

// readAtMs is when the three refreshes happen.
var readAtMs = [refreshes]int64{40, 80, 120}

// Correct is the one invariant: no refresh shows a version lower than one an earlier refresh showed. A refresh with
// no answer shows nothing, so the promise has nothing to cover.
func Correct(o Outcome) bool {
	highest := int64(0)
	for _, r := range o.Readings {
		if !r.Done {
			continue
		}
		if r.Version < highest {
			return false
		}
		highest = r.Version
	}
	return true
}

// progress counts the refreshes that were answered, out of the three a case attempts.
func progress(o Outcome) int64 {
	n := int64(0)
	for _, r := range o.Readings {
		if r.Done {
			n++
		}
	}
	return n
}

// Comparison is a reader that keeps the highest version it has shown against one that shows every answer.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "each refresh shows the answer of the copy it reaches",
		With:    "the reader skips any answer below the highest version it has shown",
		Distribution: "Every case posts one new total at 0 ms " +
			"and refreshes at 40, 80 and 120 ms; " +
			"each refresh goes to a random copy other than the one before it. " +
			"Each fault case slows the leader's copy of the total " +
			"to r2 by 20 to 200 ms with probability 0.79 " +
			"and to r3 with probability 0.7; " +
			"the 0.79 is 0.7 plus 0.3 x 0.3, " +
			"because a fault case that draws neither slows r2, " +
			"so there is at least one fault per fault case; " +
			"the ten no-fault cases slow nothing.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_last_answer", Unit: "ms", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("m%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	slow2, slow3 := r.PerThousand(lagPerThousand), r.PerThousand(lagPerThousand)
	lag2, lag3 := r.Between(lagLoMs, lagHiMs), r.Between(lagLoMs, lagHiMs)
	n := int64(len(copies))
	reads := [refreshes]int64{1 + r.Below(n)}
	for i := 1; i < refreshes; i++ {
		reads[i] = (reads[i-1]+r.Below(n-1))%n + 1 // a different copy from the one before
	}
	if fault && !slow2 && !slow3 {
		slow2 = true // a fault case always carries a fault
	}
	pick := func(on bool, v int64) int64 {
		if fault && on {
			return v
		}
		return 0
	}
	ps := []compare.Param{
		{Name: paramLagR2, Value: pick(slow2, lag2)},
		{Name: paramLagR3, Value: pick(slow3, lag3)},
	}
	for i, v := range reads {
		ps = append(ps, compare.Param{Name: paramRead + strconv.Itoa(i+1), Value: v})
	}
	return ps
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

func caseConfig(c compare.Case, keep bool) Config {
	cfg := Config{AtMs: readAtMs, Keep: keep}
	for i := range cfg.Targets {
		n, _ := c.Param(paramRead + strconv.Itoa(i+1))
		cfg.Targets[i] = copies[n-1]
	}
	return cfg
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, caseConfig(c, with))
	w.Run(runUntilMs)
	ms, ok := lastAnswerTime(w, *out)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: refreshes,
		Values:    []int64{w.Metrics.Get("messages"), ms},
		Absent:    []bool{false, !ok},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// lastAnswerTime is the time from the last refresh's start to the answer it showed. It reports false when that
// refresh was never answered, or is marked done but the log has no read_resolved mark after it began.
func lastAnswerTime(w *sim.World, o Outcome) (int64, bool) {
	start := readAtMs[refreshes-1]
	if !o.Readings[refreshes-1].Done {
		return 0, false
	}
	last := int64(-1)
	for _, e := range w.Log.Events() {
		if e.Kind == sim.KindMark && e.Name == "read_resolved" && e.At >= start {
			last = e.At
		}
	}
	if last < 0 {
		return 0, false
	}
	return last - start, true
}
