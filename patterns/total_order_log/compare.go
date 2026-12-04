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
	firstSeed      = 6001

	updatesPerCase    = 6
	updateGapMs       = 15 // longer than the spread of the default delay, so no-fault arrivals keep their order
	latePerThousand   = 600
	lateLo            = 10 // a late window's inbound delay is 1 to H ms, H drawn from this range
	lateHi            = 100
	doublePerThousand = 500
	addLo, addHi      = 1, 5
)

// Param names: update i is 0 for a doubling or the amount of an addition; late_window_k is the largest inbound
// delay in ms of window k, or 0 when its links are normal.
func updateParam(i int) string     { return "update_" + strconv.Itoa(i+1) }
func lateWindowParam(k int) string { return "late_window_" + strconv.Itoa(k+1) }

// Correct is the one invariant: every window applied every update and all windows hold the same price.
func Correct(o Outcome) bool {
	if len(o.Windows) == 0 {
		return false
	}
	for _, w := range o.Windows {
		if len(w.Applied) != o.Total || w.Price != o.Windows[0].Price {
			return false
		}
	}
	return true
}

// progress is the number of windows that applied every update, out of the windows there are.
func progress(o Outcome) int64 {
	n := int64(0)
	for _, w := range o.Windows {
		if len(w.Applied) == o.Total {
			n++
		}
	}
	return n
}

// Comparison is a numbering sequencer against sending every update straight to every window.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "each window applies updates as they arrive",
		With:    "a sequencer numbers the updates and windows apply them in number order",
		Distribution: "Every case sends six price changes 15 ms apart from two managers " +
			"in turn; " +
			"each change doubles the price with probability 0.5 and otherwise adds an " +
			"amount drawn from 1 to 5. " +
			"Each fault case gives each of the three windows, with probability 0.6, " +
			"inbound delays of 1 to H ms on every link, with H " +
			"drawn from 10 to 100 for each such window; " +
			"if none is drawn, one random window gets one, so there is " +
			"at least one fault per fault case. " +
			"The ten no-fault cases leave every delay at the default 1 to " +
			"10 ms.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_last_window", Unit: "ms", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("t%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws every value from the case's own seed, in a fixed order, whether or not the case uses it.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	var ps []compare.Param
	for i := 0; i < updatesPerCase; i++ {
		v := int64(0)
		if !r.PerThousand(doublePerThousand) {
			v = r.Between(addLo, addHi)
		}
		ps = append(ps, compare.Param{Name: updateParam(i), Value: v})
	}
	late := make([]int64, windows)
	any := false
	for k := range late {
		on, h := r.PerThousand(latePerThousand), r.Between(lateLo, lateHi)
		if on {
			late[k], any = h, true
		}
	}
	forced, forcedH := r.Pick(windows), r.Between(lateLo, lateHi)
	if fault && !any {
		late[forced] = forcedH
	}
	for k := range late {
		v := late[k]
		if !fault {
			v = 0
		}
		ps = append(ps, compare.Param{Name: lateWindowParam(k), Value: v})
	}
	return ps
}

func paramValue(c compare.Case, name string) int64 {
	v, _ := c.Param(name)
	return v
}

// caseUpdates is the six changes a case sends: the managers take turns, 15 ms apart.
func caseUpdates(c compare.Case) []Update {
	managers := [2]string{"manager-a", "manager-b"}
	var us []Update
	for i := 0; i < updatesPerCase; i++ {
		u := Update{Manager: managers[i%2], At: int64(i) * updateGapMs, Kind: KindDouble}
		if v := paramValue(c, updateParam(i)); v != 0 {
			u.Kind, u.Arg = KindAdd, int(v)
		}
		us = append(us, u)
	}
	return us
}

func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	for k := 0; k < windows; k++ {
		if h := paramValue(c, lateWindowParam(k)); h != 0 {
			fs = append(fs, sim.Delay("*", windowName(k+1), 0, runUntilMs, 1, h))
		}
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, Config{Sequenced: with, Updates: caseUpdates(c)})
	w.Run(runUntilMs)
	last, done := lastApplied(*out)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: windows,
		Values:    []int64{w.Metrics.Get("messages"), last},
		Absent:    []bool{false, !done},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// lastApplied is the time the last window applied its last update; false when some window never did.
func lastApplied(o Outcome) (int64, bool) {
	last := int64(0)
	for _, w := range o.Windows {
		if len(w.Applied) != o.Total {
			return 0, false
		}
		last = max(last, w.DoneAt)
	}
	return last, len(o.Windows) > 0
}
