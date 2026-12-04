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
	firstSeed      = 9001
	exitCount      = 6
	firstExitMs    = 30
	exitGapMs      = 40
	maxHours       = 4
	maxChanges     = 3
	slotCount      = 7  // change slots -1 to 5: each lies between two exits, or before the first or after the last
	slotOffsetMax  = 18 // a change is 11 to 29 ms after the exit before it, and so 11 to 29 ms before the next
	slotMargin     = 11
	rateLo         = 2
	rateHi         = 12
)

// Param names for change i (1 to 3): when it happens (0 when unused), which lot, and the new rate.
func paramAt(i int) string   { return fmt.Sprintf("change%d_at_ms", i) }
func paramLot(i int) string  { return fmt.Sprintf("change%d_lot", i) }
func paramRate(i int) string { return fmt.Sprintf("change%d_rate", i) }

// Correct is the one invariant: every exit is billed once, at the rate in force when the car left.
func Correct(o Outcome, cfg Config) bool {
	return len(o.Bills) == len(cfg.Exits) && len(OutOfDate(cfg, o)) == 0
}

// Comparison is a rate table read once against a local copy kept current by the table's change stream.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "the rate table is read once, at the start",
		With:    "the service keeps a local copy current from the table's change stream",
		Distribution: "Every case has six exits 40 ms apart from 30 ms, each " +
			"in a lot drawn evenly from three " +
			"and lasting 1 to 4 hours. " +
			"Each fault case changes the rate of a drawn lot 1, 2 " +
			"or 3 times (each equally likely), " +
			"every change in a different one of seven slots, " +
			"one before the first exit, one between each pair of exits and " +
			"one after the last. " +
			"A change falls 11 to 29 ms after the slot's earlier exit, " +
			"so it reaches the service before the next exit and after the one before. " +
			"The new rate is drawn evenly from 2 to 12 and differs " +
			"from that lot's earlier rate. " +
			"Messages take 1 to 10 ms. " +
			"A change in the last slot, to a lot no later exit " +
			"uses, or one that the first " +
			"read already includes, cannot affect any bill. " +
			"The ten no-fault cases change no rate.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "bills_at_out_of_date_rate", Unit: "bills", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("s%02d", i+1), Seed: seed, Fault: fault, Params: changeParams(seed, fault)}
	}
	return cases
}

// drawExits draws the six exits from the workload stream: each lot and each stay.
func drawExits(r *sim.Rand) []Exit {
	exits := make([]Exit, exitCount)
	for i := range exits {
		exits[i] = Exit{At: firstExitMs + int64(i)*exitGapMs, Lot: r.Pick(Lots), Hours: r.Between(1, maxHours)}
	}
	return exits
}

// drawChanges draws a fault case's rate changes from the faults stream, in time order. The count, the slots, the
// offsets, the lots and the rates are always drawn, so a case's later draws do not depend on its count.
func drawChanges(r *sim.Rand) []RateChange {
	count := 1 + int(r.Below(maxChanges))
	slots := []int64{-1, 0, 1, 2, 3, 4, 5}
	r.Shuffle(len(slots), func(i, j int) { slots[i], slots[j] = slots[j], slots[i] })
	var drawn []RateChange
	for i := 0; i < maxChanges; i++ {
		offset, lot, rate := r.Between(0, slotOffsetMax), r.Pick(Lots), r.Between(rateLo, rateHi)
		if i < count {
			at := firstExitMs + exitGapMs*slots[i] + slotMargin + offset
			drawn = append(drawn, RateChange{At: at, Lot: lot, Rate: rate})
		}
	}
	slices.SortFunc(drawn, func(a, b RateChange) int { return int(a.At - b.At) })
	last := StartRates
	for i := range drawn {
		if drawn[i].Rate == last[drawn[i].Lot] {
			drawn[i].Rate++
		}
		last[drawn[i].Lot] = drawn[i].Rate
	}
	return drawn
}

// changeParams is a case's drawn changes as parameters: three triples, unused ones zero. A no-fault case draws
// the same numbers and then discards them.
func changeParams(seed uint64, fault bool) []compare.Param {
	changes := drawChanges(sim.NewWorld(seed, sim.Options{}).Stream("faults"))
	if !fault {
		changes = nil
	}
	var ps []compare.Param
	for i := 1; i <= maxChanges; i++ {
		var c RateChange
		if i <= len(changes) {
			c = changes[i-1]
		}
		ps = append(ps, compare.Param{Name: paramAt(i), Value: c.At}, compare.Param{Name: paramLot(i), Value: int64(c.Lot)},
			compare.Param{Name: paramRate(i), Value: c.Rate})
	}
	return ps
}

func param(c compare.Case, name string) int64 {
	v, _ := c.Param(name)
	return v
}

// caseChanges reads a case's changes back from its parameters.
func caseChanges(c compare.Case) []RateChange {
	var changes []RateChange
	for i := 1; i <= maxChanges; i++ {
		if at := param(c, paramAt(i)); at != 0 {
			changes = append(changes, RateChange{At: at, Lot: int(param(c, paramLot(i))), Rate: param(c, paramRate(i))})
		}
	}
	return changes
}

func caseConfig(c compare.Case, with bool) Config {
	exits := drawExits(sim.NewWorld(c.Seed, sim.Options{}).Stream("workload"))
	return Config{Stream: with, Exits: exits, Changes: caseChanges(c)}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := caseConfig(c, with)
	out, w := Scenario(c.Seed, cfg, sim.Options{MaxEvents: maxEvents})
	arm := compare.Arm{
		Correct:   Correct(*out, cfg),
		Acked:     int64(len(out.Bills)),
		Attempted: int64(len(cfg.Exits)),
		Values:    []int64{w.Metrics.Get("messages"), int64(len(OutOfDate(cfg, *out)))},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
