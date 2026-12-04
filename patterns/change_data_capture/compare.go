package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount           = 40
	faultCaseCount      = 30
	firstSeed           = 8001
	gapHi               = 30  // clerk 2 acts 0 to 30 ms after clerk 1 in a fault case
	quietGapMs          = 200 // and 200 ms after in a no-fault case, long after every message has arrived
	delayLo             = 1
	delayHi             = 60
	lossUntilMs         = 150
	lossPerThousand     = 300
	lossCasePerThousand = 400
	firstPrice          = 5
	secondPrice         = 6
)

// Param names: the gap between the two writes, the fixed delay of each of the four write links (0 for the
// default 1 to 10 ms), and whether messages to the cache are lost early in the run (1) or not (0).
const (
	paramGap    = "gap_ms"
	paramDB1    = "clerk1_to_database_ms"
	paramCache1 = "clerk1_to_cache_ms"
	paramDB2    = "clerk2_to_database_ms"
	paramCache2 = "clerk2_to_cache_ms"
	paramLossy  = "cache_loses_messages"
)

// Correct is the one invariant: once the run has caught up, the cache holds the database's price.
func Correct(o Outcome) bool { return o.Agrees() }

// Comparison is a clerk writing both stores against a cache that reads the database's change log.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "each clerk writes the database and the cache",
		With:    "clerks write the database; the cache applies its change log in order",
		Distribution: "Each fault case has two clerks set one price, clerk 2 acting " +
			"0 to 30 ms " +
			"after clerk 1, and gives each of the four write links (each " +
			"clerk to the database, " +
			"each clerk to the cache) its own fixed delay drawn evenly from " +
			"1 to 60 ms, " +
			"so every fault case carries four delay faults. " +
			"With probability 0.4, 30 per cent of messages to the cache are " +
			"also lost before 150 ms. " +
			"The ten no-fault cases act 200 ms apart over the default 1 " +
			"to 10 ms delays, with no loss. " +
			"A fault case whose delays leave both stores in the same order, " +
			"and lose nothing, cannot fail.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_last_cache_change", Unit: "ms", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("c%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws a case's race from the case's own seed, in a fixed order. A no-fault case draws the same
// numbers and then replaces them, so the streams do not shift between the groups.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	gap := r.Between(0, gapHi)
	d := [4]int64{}
	for i := range d {
		d[i] = r.Between(delayLo, delayHi)
	}
	lossy := r.PerThousand(lossCasePerThousand)
	if !fault {
		gap, d, lossy = quietGapMs, [4]int64{}, false
	}
	loss := int64(0)
	if lossy {
		loss = 1
	}
	return []compare.Param{
		{Name: paramGap, Value: gap},
		{Name: paramDB1, Value: d[0]}, {Name: paramCache1, Value: d[1]},
		{Name: paramDB2, Value: d[2]}, {Name: paramCache2, Value: d[3]},
		{Name: paramLossy, Value: loss},
	}
}

func param(c compare.Case, name string) int64 {
	v, _ := c.Param(name)
	return v
}

// caseOptions turns a case's drawn race into the same fault kinds the example uses.
func caseOptions(c compare.Case) sim.Options {
	var fs []sim.Fault
	for _, l := range []struct{ from, to, name string }{
		{"clerk1", dbNode, paramDB1}, {"clerk1", cacheNode, paramCache1},
		{"clerk2", dbNode, paramDB2}, {"clerk2", cacheNode, paramCache2},
	} {
		if d := param(c, l.name); d != 0 {
			fs = append(fs, sim.Delay(l.from, l.to, 0, runUntilMs, d, d))
		}
	}
	if param(c, paramLossy) != 0 {
		for _, from := range []string{"clerk1", "clerk2", dbNode} {
			fs = append(fs, sim.Drop(from, cacheNode, 0, lossUntilMs, lossPerThousand))
		}
	}
	return sim.Options{Faults: fs}
}

func caseConfig(c compare.Case, with bool) Config {
	return Config{Log: with, Updates: []Update{{At: 0, Price: firstPrice}, {At: param(c, paramGap), Price: secondPrice}}}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	opts := caseOptions(c)
	opts.MaxEvents = maxEvents
	out, w := Scenario(c.Seed, caseConfig(c, with), opts)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     int64(out.CacheApplied),
		Attempted: 2,
		Values:    []int64{w.Metrics.Get("messages"), out.CacheChangedAt},
		Absent:    []bool{false, out.CacheApplied == 0},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
