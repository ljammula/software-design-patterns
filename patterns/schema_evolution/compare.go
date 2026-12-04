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
	cardsPerCase   = 12

	writerNewPerK  = 500 // per thousand: a card is written by release 2
	readerNewPerK  = 500 // per thousand: a card is read by release 2
	updatePerK     = 400 // per thousand: old or new code reads the card, changes the postcode and writes it back
	updaterNewPerK = 500 // per thousand: that code is release 2
)

// Param names: the release that audits updated cards, and how many cards pass between different releases.
const (
	paramLatest = "latest_release"
	paramMixed  = "cards_across_releases"
)

// Comparison is tagged fields against positional fields, over rolling upgrades with a drawn mix of releases.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "fields stored by position",
		With:    "tagged fields, defaults, unknown fields kept",
		Distribution: "Each fault case passes 12 cards through a rollout of releases 1 and 2. " +
			"For every card, release 2 writes it with probability 0.5, release 2 reads " +
			"it with probability 0.5, " +
			"and with probability 0.4 some release reads it, changes the postcode and writes it back, " +
			"that release being 2 with probability 0.5; release 2 then audits it. " +
			"A card is across releases when its writer and reader differ or its " +
			"updater is release 1 or differs from its writer. " +
			"If none of the 12 is, the first card's reader is switched to " +
			"the other release, " +
			"which has probability 0.35 to the power 12, about 3 in a million; " +
			"so every fault case has at least one card across releases. " +
			"The ten no-fault cases run one release for every step, release 1 in " +
			"five of them and release 2 in five.",
		Metrics: []compare.Metric{{Name: "bytes_per_record", Unit: "bytes", Better: "lower"}},
		Cases:   drawCases(),
		Run:     runCase,
	}
}

func drawCases() []compare.Case {
	cases := make([]compare.Case, caseCount)
	for i := range cases {
		seed := uint64(firstSeed + i)
		fault := i < faultCaseCount
		latest, steps := drawSteps(seed, fault, i)
		cases[i] = compare.Case{ID: fmt.Sprintf("s%02d", i+1), Seed: seed, Fault: fault, Params: []compare.Param{
			{Name: paramLatest, Value: int64(latest)}, {Name: paramMixed, Value: int64(crossing(steps, latest))},
		}}
	}
	return cases
}

// drawSteps draws every number from the case's own faults stream, in a fixed order. A no-fault case runs one
// release throughout: release 1 when its index is even, release 2 when odd.
func drawSteps(seed uint64, fault bool, index int) (int, []Step) {
	w := sim.NewWorld(seed, sim.Options{})
	r := w.Stream("faults")
	cards := DrawCards(w.Stream("workload"), cardsPerCase)
	steps := make([]Step, cardsPerCase)
	for i := range steps {
		steps[i] = Step{Card: cards[i], Writer: pick(r.PerThousand(writerNewPerK)), Reader: pick(r.PerThousand(readerNewPerK))}
		upd, updNew := r.PerThousand(updatePerK), r.PerThousand(updaterNewPerK)
		if upd {
			steps[i].Updater = pick(updNew)
		}
	}
	if !fault {
		only := releaseOld + index%2
		for i := range steps {
			steps[i].Writer, steps[i].Reader = only, only
			if steps[i].Updater != 0 {
				steps[i].Updater = only
			}
		}
		return only, steps
	}
	forceCrossing(steps, releaseNew)
	return releaseNew, steps
}

// forceCrossing makes the first card cross releases when no card does, so a fault case always has a fault.
func forceCrossing(steps []Step, latest int) {
	if crossing(steps, latest) == 0 {
		steps[0].Reader = releaseOld + releaseNew - steps[0].Writer // the other release than the writer
	}
}

func pick(newRelease bool) int {
	if newRelease {
		return releaseNew
	}
	return releaseOld
}

// crossing counts the cards that pass between different releases.
func crossing(steps []Step, latest int) int {
	n := 0
	for _, s := range steps {
		if s.Writer != s.Reader || (s.Updater != 0 && (s.Updater != s.Writer || s.Updater != latest)) {
			n++
		}
	}
	return n
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	index := int(c.Seed - firstSeed)
	latest, steps := drawSteps(c.Seed, c.Fault, index)
	w := sim.NewWorld(c.Seed, sim.Options{MaxEvents: maxEvents})
	out, err := Run(w.Disk("store"), w.Log, Config{Tagged: with, Latest: latest, Steps: steps})
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	arm := compare.Arm{
		Correct:   Correct(out),
		Acked:     int64(out.Done),
		Attempted: int64(out.Records),
		Values:    []int64{out.WrittenBytes / int64(out.Records)},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
