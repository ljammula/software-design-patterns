package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 11001

	crashStartLoMs = 1
	crashStartHiMs = 40
	crashLenLoMs   = 20
	crashLenHiMs   = 120
	slowLoMs       = 20
	slowHiMs       = 40
	slowSpanMs     = 10

	deskCrashPerThousand  = 500
	roadsCrashPerThousand = 300
	parksCrashPerThousand = 400
	slowPerThousand       = 400
)

// Param names: for each node, when its crash starts (0 when it does not crash) and how long it lasts, and
// the low end of the extra delay on the roads office's replies to the desk (0 when the link is normal).
const (
	paramDeskCrash  = "desk_crash_at_ms"
	paramDeskLen    = "desk_crash_ms"
	paramRoadsCrash = "roads_crash_at_ms"
	paramRoadsLen   = "roads_crash_ms"
	paramParksCrash = "parks_crash_at_ms"
	paramParksLen   = "parks_crash_ms"
	paramSlow       = "roads_reply_delay_ms"
)

// progress counts the offices that recorded a decision, committed or aborted, out of the two, so an arm
// that stays consistent by leaving everyone undecided shows up.
func progress(o Outcome) int64 {
	n := int64(0)
	for _, s := range o.Final {
		if s != "" {
			n++
		}
	}
	return n
}

// Comparison is two-phase commit against telling each office in turn, over crashes of the desk and of
// the offices.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "the desk tells each office in turn and keeps no record",
		With:    "two-phase commit: collect votes, log the decision, then tell",
		Distribution: "Each fault case crashes the desk with probability 0.5, " +
			"the roads office with probability 0.3 " +
			"and the parks office with probability 0.4. " +
			"Each crash starts at a uniform 1 to 40 ms " +
			"and lasts a uniform 20 to 120 ms. " +
			"With probability 0.4 the roads office's replies to the desk " +
			"are delayed by 20 to 40 ms, plus up to 10 ms of jitter. " +
			"A case that draws no crash crashes the desk, " +
			"so every fault case has at least one crash, " +
			"and the desk's total crash probability is 0.71. " +
			"The ten no-fault cases have no crash and normal links.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "disk_syncs", Unit: "syncs", Better: "lower"},
			{Name: "blocked_ms", Unit: "ms", Better: "lower"},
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

// crashDraw is one node's drawn crash: whether it happens, when and for how long.
type crashDraw struct {
	on        bool
	at, lasts int64
}

func drawCrash(r *sim.Rand, perThousand int64) crashDraw {
	on := r.PerThousand(perThousand)
	at := r.Between(crashStartLoMs, crashStartHiMs)
	lasts := r.Between(crashLenLoMs, crashLenHiMs)
	return crashDraw{on: on, at: at, lasts: lasts}
}

// drawParams draws every number from the case's own faults stream, in a fixed order, for both groups.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	desk := drawCrash(r, deskCrashPerThousand)
	roads := drawCrash(r, roadsCrashPerThousand)
	parks := drawCrash(r, parksCrashPerThousand)
	slowOn := r.PerThousand(slowPerThousand)
	slow := r.Between(slowLoMs, slowHiMs)
	if !fault {
		return zeroParams()
	}
	if !desk.on && !roads.on && !parks.on {
		desk.on = true // a fault case always carries a crash
	}
	if !slowOn {
		slow = 0
	}
	return []compare.Param{
		crashParam(paramDeskCrash, desk), {Name: paramDeskLen, Value: crashLen(desk)},
		crashParam(paramRoadsCrash, roads), {Name: paramRoadsLen, Value: crashLen(roads)},
		crashParam(paramParksCrash, parks), {Name: paramParksLen, Value: crashLen(parks)},
		{Name: paramSlow, Value: slow},
	}
}

func zeroParams() []compare.Param {
	names := []string{paramDeskCrash, paramDeskLen, paramRoadsCrash, paramRoadsLen, paramParksCrash, paramParksLen, paramSlow}
	ps := make([]compare.Param, len(names))
	for i, n := range names {
		ps[i] = compare.Param{Name: n}
	}
	return ps
}

func crashParam(name string, c crashDraw) compare.Param {
	if !c.on {
		return compare.Param{Name: name}
	}
	return compare.Param{Name: name, Value: c.at}
}

func crashLen(c crashDraw) int64 {
	if !c.on {
		return 0
	}
	return c.lasts
}

// caseFaults turns a case's drawn crashes and slow link into the fault kinds the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	for _, n := range []struct{ node, at, lasts string }{
		{deskNode, paramDeskCrash, paramDeskLen},
		{roadsNode, paramRoadsCrash, paramRoadsLen},
		{parksNode, paramParksCrash, paramParksLen},
	} {
		at, _ := c.Param(n.at)
		lasts, _ := c.Param(n.lasts)
		if at > 0 {
			fs = append(fs, sim.Crash(n.node, at, at+lasts))
		}
	}
	if slow, _ := c.Param(paramSlow); slow > 0 {
		fs = append(fs, sim.Delay(roadsNode, deskNode, 0, runUntilMs, slow, slow+slowSpanMs))
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	disks := Disks{Desk: w.Disk(deskNode), Roads: w.Disk(roadsNode), Parks: w.Disk(parksNode)}
	out := Run(w, w, w.Log, Config{TwoPhase: with}, disks)
	w.Run(runUntilMs)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: 2,
		Values:    []int64{w.Metrics.Get("messages"), w.Metrics.Get("disk_syncs"), BlockedMs(*out, runUntilMs)},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
