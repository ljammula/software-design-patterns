package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 10001

	farmCount       = 3
	wantUnits       = 15
	startMaxMs      = 150 // a fault case starts each farm at a uniform time from 0 to 150 ms
	calmGapMs       = 300 // a no-fault case starts the farms this far apart, so no two overlap
	thinkLoMs       = 5
	thinkHiMs       = 25
	slowLoMs        = 5
	slowHiMs        = 40
	slowSpanMs      = 10
	slowPerThousand = 700
)

var farmNames = [farmCount]string{"orchard", "paddock", "vineyard"}

// The farms start with these allotments: 80 of the 100 units, so one raise of 15 fits and two do not.
var farmAllotted = [farmCount]int64{40, 30, 10}

// Param names, one set per farm: when it starts, how long it waits between its read and its commit, and the
// low end of the extra delay on its link to the register (0 when the link is normal).
func startParam(i int) string { return "start_" + farmNames[i] + "_ms" }
func thinkParam(i int) string { return "think_" + farmNames[i] + "_ms" }
func slowParam(i int) string  { return "slow_" + farmNames[i] + "_ms" }

// progress counts the farms that got an answer, granted or declined, out of the farms that asked, so an
// arm that stays correct by aborting everyone shows up.
func progress(o Outcome) int64 {
	n := int64(0)
	for _, r := range o.Results {
		if r.Granted || r.Declined {
			n++
		}
	}
	return n
}

// Comparison is serializable snapshot isolation against snapshot isolation alone, over farms whose reads
// and commits overlap.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "snapshot isolation alone: only two writes to one row clash",
		With:    "read tracking: abort a commit whose read was overtaken and whose write was read",
		Distribution: "Three farms each ask for 15 more units of a 100-unit limit, " +
			"starting from 80 allotted. " +
			"Each fault case starts every farm at a uniform time from 0 to 150 ms, " +
			"makes each farm wait a uniform 5 to 25 ms " +
			"between its read and its commit, " +
			"and, with probability 0.7 per farm, " +
			"adds 5 to 40 ms, plus up to 10 ms of jitter, " +
			"to its link to the register. " +
			"A case that draws no slow link gets one on the first farm, " +
			"so every fault case has at least one fault. " +
			"The ten no-fault cases start the farms 300 ms apart " +
			"on normal links, so no two overlap.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "aborts", Unit: "commits", Better: "lower"},
			{Name: "virtual_ms_to_last_answer", Unit: "ms", Better: "lower"},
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

// drawParams draws every number from the case's own faults stream, in a fixed order, for both groups.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	var starts, thinks, slows [farmCount]int64
	for i := range starts {
		starts[i] = r.Between(0, startMaxMs)
	}
	for i := range thinks {
		thinks[i] = r.Between(thinkLoMs, thinkHiMs)
	}
	anySlow := false
	for i := range slows {
		on := r.PerThousand(slowPerThousand)
		lo := r.Between(slowLoMs, slowHiMs)
		if on {
			slows[i], anySlow = lo, true
		}
	}
	if fault && !anySlow {
		slows[0] = r.Between(slowLoMs, slowHiMs) // a fault case always carries a fault
	}
	var ps []compare.Param
	for i := 0; i < farmCount; i++ {
		start, slow := starts[i], slows[i]
		if !fault {
			start, slow = int64(i)*calmGapMs, 0
		}
		ps = append(ps,
			compare.Param{Name: startParam(i), Value: start},
			compare.Param{Name: thinkParam(i), Value: thinks[i]},
			compare.Param{Name: slowParam(i), Value: slow})
	}
	return ps
}

func caseFarms(c compare.Case) []Farm {
	fs := make([]Farm, farmCount)
	for i := range fs {
		start, _ := c.Param(startParam(i))
		think, _ := c.Param(thinkParam(i))
		fs[i] = Farm{Name: farmNames[i], Allotted: farmAllotted[i], Want: wantUnits, StartAt: start, ThinkMs: think}
	}
	return fs
}

// caseFaults turns the drawn slow links into the same fault kind the example's network uses for delay.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	for i := 0; i < farmCount; i++ {
		if slow, _ := c.Param(slowParam(i)); slow > 0 {
			fs = append(fs, sim.Delay(farmNames[i], registerNode, 0, runUntilMs, slow, slow+slowSpanMs))
		}
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, Config{Track: with}, caseFarms(c))
	w.Run(runUntilMs)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: farmCount,
		Values:    []int64{w.Metrics.Get("messages"), out.Aborts, out.DoneAt},
		Absent:    []bool{false, false, out.DoneAt == 0},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
