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
	firstSeed      = 5001
	runWindows     = 8
	allowedLateMs  = 400 // covers the longest delay a case can draw
)

// Param names: the slow hut (1 to 3, 0 for none), when its link slows, for how long, and the delay range.
const (
	paramHut    = "slow_hut"
	paramStart  = "slow_from_ms"
	paramLength = "slow_for_ms"
	paramLo     = "delay_lo_ms"
	paramHi     = "delay_hi_ms"
)

// Correct is the one invariant: every window the desk emitted carries the true count for that window, every
// window that holds a reading was emitted, and none was emitted twice.
func Correct(o Outcome) bool {
	seen := make([]bool, len(o.True))
	for _, e := range o.Emitted {
		if e.Window >= len(o.True) || seen[e.Window] || e.Count != o.True[e.Window] {
			return false
		}
		seen[e.Window] = true
	}
	for j, n := range o.True {
		if n > 0 && !seen[j] {
			return false
		}
	}
	return true
}

// progress counts the windows holding readings that were emitted at all, out of those that hold readings,
// so an arm that passes by emitting nothing shows up.
func progress(o Outcome) (acked, attempted int64) {
	seen := make([]bool, len(o.True))
	for _, e := range o.Emitted {
		if e.Window < len(seen) {
			seen[e.Window] = true
		}
	}
	for j, n := range o.True {
		if n > 0 {
			attempted++
			if seen[j] {
				acked++
			}
		}
	}
	return acked, attempted
}

// Comparison is windows by event time with a watermark against windows by arrival time.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "windows by arrival time",
		With:    "windows by event time, watermark, 400 ms allowed lateness",
		Distribution: "Three huts read every 20 ms in the first 80 " +
			"ms of each 100 ms window, " +
			"with probability 0.7 at each tick, for 8 windows. " +
			"Each fault case slows one hut's link to the desk: " +
			"the hut is drawn uniformly from the three, the start " +
			"time from 0 to 380 ms in steps of 20, " +
			"" +
			"the length from 100 to 400 ms in steps of 20, " +
			"the shortest delay from 150, 200, 250 or 300 ms, " +
			"and the longest from the shortest up to 100 ms " +
			"more, every value equally likely; " +
			"so no delay passes 400 ms and every fault case has the slow link. " +
			"The ten no-fault cases leave every link at 1 to 10 ms.",
		Metrics: []compare.Metric{
			{Name: "virtual_ms_from_window_end_to_emit", Unit: "ms", Better: "lower"},
			{Name: "peak_readings_held", Unit: "readings", Better: "lower"},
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
	hut := 1 + r.Below(huts)
	start := 20 * r.Below(20)
	length := 100 + 20*r.Below(16)
	lo := 150 + 50*r.Below(4)
	hi := lo + r.Below(101)
	if !fault {
		hut, start, length, lo, hi = 0, 0, 0, 0, 0
	}
	return []compare.Param{
		{Name: paramHut, Value: hut}, {Name: paramStart, Value: start}, {Name: paramLength, Value: length},
		{Name: paramLo, Value: lo}, {Name: paramHi, Value: hi},
	}
}

// caseFaults turns a case's drawn parameters into the one slow-link fault, or none.
func caseFaults(c compare.Case) []sim.Fault {
	hut, _ := c.Param(paramHut)
	if hut == 0 {
		return nil
	}
	start, _ := c.Param(paramStart)
	length, _ := c.Param(paramLength)
	lo, _ := c.Param(paramLo)
	hi, _ := c.Param(paramHi)
	return []sim.Fault{sim.Delay(hutName(int(hut)), deskNode, start, start+length, lo, hi)}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := Config{Windows: runWindows, EventTime: with, LatenessMs: allowedLateMs}
	out, w := scenarioCapped(c.Seed, cfg, caseFaults(c), maxEvents)
	acked, attempted := progress(*out)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     acked,
		Attempted: attempted,
		Values:    []int64{worstEmitDelay(*out), out.PeakHeld},
		Absent:    []bool{len(out.Emitted) == 0, false},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// worstEmitDelay is the longest time from a window's end to its emission, over the emitted windows.
func worstEmitDelay(o Outcome) int64 {
	delays := []int64{0}
	for _, e := range o.Emitted {
		delays = append(delays, e.AtMs-int64(e.Window+1)*windowMs)
	}
	return slices.Max(delays)
}
