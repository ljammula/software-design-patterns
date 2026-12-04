package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 5001
	seedsPerPoint = 4
	diedAtMs      = 20000
	runUntilMs    = 24000
	maxFalseWith  = 3 // the claim: the adaptive arm never suspects a live taxi more often than this
)

var (
	spreadSweep = []int64{20, 100, 300}
	fixedSweep  = []int64{150, 250, 400}
)

// Param names: how much longer than 20 ms a message can take, and the fixed arm's timeout.
const (
	paramSpread = "delay_spread_ms"
	paramFixed  = "fixed_timeout_ms"
)

// Comparison is the adaptive timeout against a fixed one over a sweep of delay spread and fixed timeout.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "a fixed timeout after each message",
		With:    "mean gap plus 4 mean deviations of the last 20 gaps",
		Distribution: "No crashes except the monitored radio's. Each case is one taxi that " +
			"sends a message every 100 ms " +
			"for 20000 ms and then goes silent for 4000 ms. " +
			"Every message takes 20 ms plus a uniform extra of 0 to " +
			"20, 100 or 300 ms, " +
			"so two arrivals can be spread by up to 100 plus twice that extra. " +
			"The fixed arm waits 150, 250 or 400 ms after each message; " +
			"the adaptive arm ignores that value, starts at 400 ms and learns after 8 gaps. " +
			"All nine pairs of spread and fixed timeout run with four seeds, " +
			"and both arms of a case see the same seed. " +
			"The claim's rule was written after looking at this sweep.",
		Metrics: []compare.Metric{
			{Name: "false_suspicions", Unit: "suspicions", Better: "lower"},
			{Name: "detection_ms", Unit: "ms", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim(cases),
		Params: []compare.ParamSweep{
			{Name: paramSpread},
			{Name: paramFixed},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, spread := range spreadSweep {
		for _, fixed := range fixedSweep {
			for i := 0; i < seedsPerPoint; i++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("s%03d-f%03d-%d", spread, fixed, i+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramSpread, Value: spread}, {Name: paramFixed, Value: fixed},
				}})
			}
		}
	}
	return cases
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	spread, _ := c.Param(paramSpread)
	fixed, _ := c.Param(paramFixed)
	cfg := Config{FixedMs: fixed, Adaptive: with}
	out, w := Simulate(Scenario{Seed: c.Seed, SpreadMs: spread, DiedAtMs: diedAtMs, RunUntilMs: runUntilMs}, cfg, maxEvents)
	after, detected := DetectedAfter(*out, diedAtMs)
	arm := compare.Arm{
		Correct:   detected,
		Acked:     int64(out.Beats),
		Attempted: int64(out.Beats),
		Values:    []int64{FalseSuspicions(*out, diedAtMs), after},
		Absent:    []bool{false, !detected},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// maxGapMs is the longest gap between two arrivals a case can produce: the interval plus the spread.
func maxGapMs(spread int64) int64 { return intervalMs + spread }

// tally counts what the claim reports over the cases.
type tally struct {
	cases, short, shortFewer     int // cases, cases whose fixed timeout is below the longest gap, and those where the adaptive arm had fewer false suspicions
	moreFalse, slower            int // cases where the adaptive arm had more false suspicions, and where it detected later
	worstWith, worstWithout      int64
	worstShortWith, bestShortFix int64 // among the short cases: most false suspicions with the adaptive arm, fewest with the fixed arm
	worstSlower                  int64
}

func count(cases []compare.Case, without, with []compare.Arm) tally {
	t := tally{bestShortFix: -1}
	for i, c := range cases {
		spread, _ := c.Param(paramSpread)
		fixed, _ := c.Param(paramFixed)
		fw, fa := without[i].Values[0], with[i].Values[0]
		dw, da := without[i].Values[1], with[i].Values[1]
		t.cases++
		t.worstWith, t.worstWithout = max(t.worstWith, fa), max(t.worstWithout, fw)
		if fa > fw {
			t.moreFalse++
		}
		if da > dw {
			t.slower++
			t.worstSlower = max(t.worstSlower, da-dw)
		}
		if fixed < maxGapMs(spread) {
			t.short++
			if fa < fw {
				t.shortFewer++
			}
			t.worstShortWith = max(t.worstShortWith, fa)
			if t.bestShortFix < 0 || fw < t.bestShortFix {
				t.bestShortFix = fw
			}
		}
	}
	return t
}

// claim states what holds. Where the fixed timeout is below the longest gap two arrivals can have, the fixed arm
// suspects a live taxi, and the claim is that the adaptive arm suspects fewer times in each such case and
// never more than 3 in any case. The rule that picks those cases was written after looking at this sweep.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		t := count(cases, without, with)
		ok := t.short > 0 && t.shortFewer == t.short && t.worstWith <= maxFalseWith
		return ok, fmt.Sprintf(
			"Where the fixed timeout was below the longest possible gap (%d of %d cases), "+
				"the adaptive arm had fewer false suspicions in %d of them: at "+
				"most %d against at least %d for the fixed arm. "+
				"In every case the adaptive arm had at most %d (fixed arm: at most %d). "+
				"The adaptive arm had more false suspicions than the fixed arm in %d cases, "+
				"and noticed the dead radio later in %d cases, by up to %d ms.",
			t.short, t.cases, t.shortFewer, t.worstShortWith, t.bestShortFix, t.worstWith, t.worstWithout,
			t.moreFalse, t.slower, t.worstSlower)
	}
}
