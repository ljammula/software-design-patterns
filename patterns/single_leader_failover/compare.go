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

	crashLoMs       = 30
	crashHiMs       = 125
	lagPerThousand  = 600
	lagLoMs         = 70
	lagHiMs         = 150
	lagJitterMs     = 10
	comparisonJobs  = 5
	firstJobMs      = 10
	jobGapMs        = 25
	noValueSentinel = 0
)

// Param names: when the main desk crashes, and how late its copies reach each back desk; 0 when absent.
const (
	paramCrash   = "crash_at_ms"
	paramLagEast = "lag_east_ms"
	paramLagWest = "lag_west_ms"
)

// Correct is the one invariant: every job the client was told was stored is on the desk in charge when
// the client asks it. A check that never completed does not count as correct.
func Correct(o Outcome) bool { return o.Checked && len(o.Lost) == 0 }

// progress counts the jobs acknowledged, out of the jobs attempted, so an arm that stays correct by
// acknowledging nothing shows up.
func progress(o Outcome) int64 { return int64(len(o.Acked)) }

// Comparison is the two safeguards together against an asynchronous leader with a naive promotion.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "acknowledge at once, promote the first answer",
		With:    "acknowledge after one follower, promote the longest log",
		Distribution: "Each fault case crashes the main desk " +
			"at a uniform time of 30 to 125 ms, " +
			"while the client sends five jobs 25 ms apart from 10 ms. " +
			"With probability 0.6 for each back desk, the main desk's copies to it " +
			"also arrive late: a uniform 70 to 150 ms, " +
			"plus up to 10 ms of jitter. " +
			"The ten no-fault cases have no crash and no late copies.",
		Metrics: []compare.Metric{
			{Name: "virtual_ms_per_write", Unit: "ms", Better: "lower"},
			{Name: "messages", Unit: "messages", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("s%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws every number from the case's own faults stream, in a fixed order.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	crash := r.Between(crashLoMs, crashHiMs)
	lag := func() int64 {
		late, ms := r.PerThousand(lagPerThousand), r.Between(lagLoMs, lagHiMs)
		if late && fault {
			return ms
		}
		return noValueSentinel
	}
	east, west := lag(), lag()
	if !fault {
		crash = noValueSentinel
	}
	return []compare.Param{{Name: paramCrash, Value: crash}, {Name: paramLagEast, Value: east}, {Name: paramLagWest, Value: west}}
}

// caseFaults turns a case's drawn parameters into the fault kinds the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	if at, _ := c.Param(paramCrash); at != 0 {
		fs = append(fs, sim.Crash(mainDesk, at, runUntilMs+1))
	}
	for _, d := range []struct{ param, to string }{{paramLagEast, eastDesk}, {paramLagWest, westDesk}} {
		if ms, _ := c.Param(d.param); ms != 0 {
			fs = append(fs, sim.Delay(mainDesk, d.to, 0, runUntilMs, ms, ms+lagJitterMs))
		}
	}
	return fs
}

func comparisonWrites() []int64 {
	at := make([]int64, comparisonJobs)
	for i := range at {
		at[i] = firstJobMs + int64(i)*jobGapMs
	}
	return at
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := Config{AckAfterFollower: with, PromoteLongest: with}
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg, comparisonWrites())
	w.Run(runUntilMs)
	perWrite, any := msPerWrite(*out)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: out.Attempted,
		Values:    []int64{perWrite, w.Metrics.Get("messages")},
		Absent:    []bool{!any, false},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// msPerWrite is the mean ms from send to acknowledgement over the acknowledged jobs, and false when
// none was acknowledged.
func msPerWrite(o Outcome) (int64, bool) {
	if len(o.Acked) == 0 {
		return 0, false
	}
	return o.AckWaitMs / int64(len(o.Acked)), true
}
