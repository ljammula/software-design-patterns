package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 7001
	readings       = 10
	firstCrashLo   = 20
	firstCrashHi   = 400
	downLo         = 30
	downHi         = 120
	gapLo          = 30
	gapHi          = 150
	secondPerMille = 400
)

// Param names: when the consumer first crashes (0 for no crash) and how long it stays down, then the same for a
// second crash (0 for none).
const (
	paramCrash1 = "first_crash_at_ms"
	paramDown1  = "first_down_for_ms"
	paramCrash2 = "second_crash_at_ms"
	paramDown2  = "second_down_for_ms"
)

// Correct is the one invariant: every reading the sensor sent is in the consumer's database at least once.
func Correct(o Outcome, want int) bool { return len(Missing(o, want)) == 0 }

// Comparison is a broker that forgets each reading as it hands it out against a log with committed offsets.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "broker hands out each reading once and forgets it",
		With:    "broker keeps a log; the consumer commits its offset after storing",
		Distribution: "Each fault case crashes the consumer at a time drawn evenly from " +
			"20 to 220 ms, " +
			"and restarts it 30 to 120 ms later. " +
			"With probability 0.4 it crashes a second time, " +
			"30 to 150 ms after the first restart, and stays down 30 " +
			"to 120 ms. " +
			"The sensor sends 10 readings, one every 40 ms, in every case. " +
			"A crash while the consumer is idle, or before the first reading " +
			"is handed out, loses nothing, " +
			"so some fault cases cannot fail. " +
			"The ten no-fault cases have no crash.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_all_stored", Unit: "ms", Better: "lower"},
			{Name: "repeat_stores", Unit: "stores", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("b%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws a case's crashes from the case's own seed, in a fixed order. A no-fault case draws the same
// numbers and then discards them, so the streams do not shift between the groups.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	at1, down1 := r.Between(firstCrashLo, firstCrashHi), r.Between(downLo, downHi)
	second := r.PerThousand(secondPerMille)
	at2, down2 := at1+down1+r.Between(gapLo, gapHi), r.Between(downLo, downHi)
	if !fault {
		at1, down1, second = 0, 0, false
	}
	if !second {
		at2, down2 = 0, 0
	}
	return []compare.Param{
		{Name: paramCrash1, Value: at1}, {Name: paramDown1, Value: down1},
		{Name: paramCrash2, Value: at2}, {Name: paramDown2, Value: down2},
	}
}

func param(c compare.Case, name string) int64 {
	v, _ := c.Param(name)
	return v
}

// caseFaults turns a case's drawn crashes into the same fault the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	if at := param(c, paramCrash1); at != 0 {
		fs = append(fs, sim.Crash(consumerNode, at, at+param(c, paramDown1)))
	}
	if at := param(c, paramCrash2); at != 0 {
		fs = append(fs, sim.Crash(consumerNode, at, at+param(c, paramDown2)))
	}
	return fs
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := Config{Log: with, Readings: readings}
	out, w := Scenario(c.Seed, cfg, caseFaults(c), maxEvents)
	arm := compare.Arm{
		Correct:   Correct(*out, readings),
		Acked:     int64(len(distinct(out.Stored))),
		Attempted: readings,
		Values:    []int64{w.Metrics.Get("messages"), out.DoneAt, int64(len(out.Stored) - len(distinct(out.Stored)))},
		Absent:    []bool{false, out.DoneAt == 0, false},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
