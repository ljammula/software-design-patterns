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

	monitors    = 4
	rounds      = 12
	minStart    = 30
	maxStart    = 100
	minGapMs    = 1
	maxGapMs    = 60
	switchLagMs = 12
	minSwitchAt = 2
	maxSwitchAt = 6
)

// Param names: when the first monitor is upgraded, the gap between upgrades (0 when all switch at once),
// and the order as the monitor number upgraded first, second, third and fourth.
const (
	paramStart = "first_upgrade_ms"
	paramGap   = "gap_ms"
	paramOrder = "order_"
)

// Correct is the one invariant: every message between any two releases is processed.
func Correct(o Outcome) bool { return o.Sent > 0 && o.Processed == o.Sent }

// Comparison is tolerant readers against strict readers during a rolling upgrade.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "strict readers",
		With:    "tolerant readers",
		Distribution: "Four monitors each send every other monitor a reading every " +
			"25 ms for twelve rounds. " +
			"A fault case upgrades the monitors one at a time in a random order, " +
			"starting at a random time from 30 to 100 ms " +
			"with a random gap of 1 to 60 ms between " +
			"upgrades, " +
			"so with the shortest gaps the mixed window can fall " +
			"between two rounds with no message in flight. " +
			"The ten no-fault cases switch all four monitors at the " +
			"same instant, between two rounds, " +
			"so no message meets a monitor of the other release.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "rejected_messages", Unit: "messages", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("u%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	order := make([]int64, monitors)
	for i := range order {
		order[i] = int64(i + 1)
	}
	r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	start, gap := r.Between(minStart, maxStart), r.Between(minGapMs, maxGapMs)
	at := r.Between(minSwitchAt, maxSwitchAt)*roundEveryMs + switchLagMs
	if !fault {
		start, gap = at, 0
	}
	ps := []compare.Param{{Name: paramStart, Value: start}, {Name: paramGap, Value: gap}}
	for i, m := range order {
		ps = append(ps, compare.Param{Name: paramOrder + strconv.Itoa(i+1), Value: m})
	}
	return ps
}

// upgradeTimes gives each monitor its upgrade time from the case's order, start and gap.
func upgradeTimes(c compare.Case) []int64 {
	start, _ := c.Param(paramStart)
	gap, _ := c.Param(paramGap)
	at := make([]int64, monitors)
	for slot := 0; slot < monitors; slot++ {
		m, _ := c.Param(paramOrder + strconv.Itoa(slot+1))
		at[m-1] = start + int64(slot)*gap
	}
	return at
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := Config{Tolerant: with, Monitors: monitors, Rounds: rounds, UpgradeAt: upgradeTimes(c)}
	w := sim.NewWorld(c.Seed, sim.Options{MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     out.Processed,
		Attempted: out.Sent,
		Values:    []int64{w.Metrics.Get("messages"), out.Rejected},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
