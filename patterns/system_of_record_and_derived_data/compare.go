package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 9001
	runUntilMs     = 800
	pollEveryMs    = 20
	auditAtMs      = 700
	editEveryMs    = 30
	firstEditMs    = 20
	editCount      = 8

	appCrashPerThousand   = 700
	indexCrashPerThousand = 500
	crashLoMs             = 10
	crashHiMs             = 240
	downLoMs              = 20
	downHiMs              = 120
)

// Param names: when each node crashes (0 for no crash) and how long it stays down.
const (
	paramAppCrash   = "app_crash_at_ms"
	paramAppDown    = "app_down_for_ms"
	paramIndexCrash = "index_crash_at_ms"
	paramIndexDown  = "index_down_for_ms"
)

// editScript is the same eight edits in every case: four items, each edited twice.
var editScript = []struct{ key, title string }{
	{"i1", "Blue Umbrella"}, {"i2", "Red Scarf"}, {"i3", "House Keys"}, {"i4", "Reading Glasses"},
	{"i1", "Blue Golf Umbrella"}, {"i2", "Red Wool Scarf"}, {"i3", "Keys On Blue Fob"}, {"i4", "Glasses In Case"},
}

// Correct is the one invariant: after the run, the index holds exactly the derived text of every item the
// database holds.
func Correct(o Outcome) bool { return o.Consistent() }

// Comparison is the app writing both stores against an index derived from the database's change log.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "the app writes the database, then the index",
		With:    "the app writes the database; the index reads its change log",
		Distribution: "Every case sends the same eight edits, one every 30 ms from 20 ms, " +
			"to four items, each edited twice. " +
			"A fault case crashes the app with probability 0.85 " +
			"and the search index with probability 0.5. " +
			"Each crash starts at a time drawn evenly from 10 to 240 ms " +
			"and lasts a time drawn evenly from 20 to 120 ms; " +
			"a crash empties the node's memory. " +
			"The 0.85 is 0.7 plus 0.3 x 0.5 x 1, because a fault case " +
			"that draws neither crash gets the app crash, " +
			"so there is at least one crash per fault case. " +
			"The database never crashes. " +
			"The index is compared with the database at 700 ms. " +
			"The ten no-fault cases have no crash.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_consistent", Unit: "ms", Better: "lower"},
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

// drawParams draws a case's crashes from the case's own seed, in a fixed order: every draw is made, then the
// ones a case does not use are zeroed.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	appOn, indexOn := r.PerThousand(appCrashPerThousand), r.PerThousand(indexCrashPerThousand)
	appAt, appDown := r.Between(crashLoMs, crashHiMs), r.Between(downLoMs, downHiMs)
	indexAt, indexDown := r.Between(crashLoMs, crashHiMs), r.Between(downLoMs, downHiMs)
	if fault && !appOn && !indexOn {
		appOn = true // a fault case always carries a crash
	}
	pick := func(on bool, v int64) int64 {
		if fault && on {
			return v
		}
		return 0
	}
	return []compare.Param{
		{Name: paramAppCrash, Value: pick(appOn, appAt)}, {Name: paramAppDown, Value: pick(appOn, appDown)},
		{Name: paramIndexCrash, Value: pick(indexOn, indexAt)}, {Name: paramIndexDown, Value: pick(indexOn, indexDown)},
	}
}

func param(c compare.Case, name string) int64 {
	v, _ := c.Param(name)
	return v
}

// caseFaults turns a case's drawn crashes into the same fault kind the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	if at := param(c, paramAppCrash); at != 0 {
		fs = append(fs, sim.Crash(appNode, at, at+param(c, paramAppDown)))
	}
	if at := param(c, paramIndexCrash); at != 0 {
		fs = append(fs, sim.Crash(indexNode, at, at+param(c, paramIndexDown)))
	}
	return fs
}

func configFor(derive bool) Config {
	edits := make([]Edit, editCount)
	for i, e := range editScript {
		edits[i] = Edit{At: firstEditMs + int64(i)*editEveryMs, Key: e.key, Title: e.title}
	}
	return Config{Derive: derive, Edits: edits, PollMs: pollEveryMs, AuditMs: auditAtMs}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	out, w := Scenario(c.Seed, configFor(with), caseFaults(c), runUntilMs, maxEvents)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     int64(out.Acked),
		Attempted: editCount,
		Values:    []int64{w.Metrics.Get("messages"), out.ConsistentAt},
		Absent:    []bool{false, out.ConsistentAt < 0},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
