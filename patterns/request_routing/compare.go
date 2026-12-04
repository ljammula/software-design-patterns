package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 4001

	moveFromMs         = 30
	moveToMs           = 520
	slowPerThousand    = 500
	slowLo, slowHi     = 40, 80
	bookingAfterMoveMs = 120
	noFaultBookingMs   = 150
	caseReads          = 10
	caseReadFirst      = 20
	caseReadEvery      = 50
	caseRefreshEvery   = 150
)

// Param names: the move time in ms (0 when the case has no move) and whether the handoff link is slow.
const (
	paramMoveAt = "move_at_ms"
	paramSlow   = "slow_handoff"
)

// Correct is the one invariant: no read is answered by a hut at a time it did not hold the row.
func Correct(o Outcome) bool { return NonOwnerAnswers(o) == 0 }

// progress counts the operations that finished, out of the reads and the booking a case attempts, so an
// arm that stays correct by not answering shows up.
func progress(o Outcome) int64 {
	n := int64(len(o.Reads))
	if o.WriteAcked {
		n++
	}
	return n
}

// Comparison is the checked, redirecting hut against a hut that answers whatever it holds.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "huts answer from whatever they hold",
		With:    "huts check ownership and redirect",
		Distribution: "Each fault case moves one row to another hut at a time " +
			"drawn uniformly from 30 to 520 ms, " +
			"while the app reads one pitch every 50 ms from 20 ms " +
			"to 470 ms " +
			"and refreshes its cached map every 150 ms; " +
			"with probability 0.5 the link carrying the row between the two huts " +
			"is also slowed to 40 to 80 ms. " +
			"The ten no-fault cases move nothing.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "slowest_read_ms", Unit: "ms", Better: "lower"},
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
		cases[i] = compare.Case{ID: fmt.Sprintf("r%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	at := r.Between(moveFromMs, moveToMs)
	slow := r.PerThousand(slowPerThousand)
	if !fault {
		return []compare.Param{{Name: paramMoveAt, Value: 0}, {Name: paramSlow, Value: 0}}
	}
	s := int64(0)
	if slow {
		s = 1
	}
	return []compare.Param{{Name: paramMoveAt, Value: at}, {Name: paramSlow, Value: s}}
}

// caseConfig is the run a case describes, for the arm with or without the check.
func caseConfig(c compare.Case, check bool) Config {
	at, _ := c.Param(paramMoveAt)
	cfg := Config{
		Check: check, Move: at != 0, MoveAt: at, Reads: caseReads, ReadFirst: caseReadFirst,
		ReadEvery: caseReadEvery, RefreshEvery: caseRefreshEvery, WriteAt: noFaultBookingMs,
	}
	if cfg.Move {
		cfg.WriteAt = at + bookingAfterMoveMs
	}
	return cfg
}

func caseFaults(c compare.Case) []sim.Fault {
	if slow, _ := c.Param(paramSlow); slow != 0 {
		return []sim.Fault{sim.Delay(hutName(movedRow), hutName(movedRow+1), 0, runUntilMs, slowLo, slowHi)}
	}
	return nil
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{Faults: caseFaults(c), MaxEvents: maxEvents})
	out := Run(w, w, w.Log, caseConfig(c, with))
	w.Run(runUntilMs)
	slowest, any := slowestRead(*out)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: caseReads + 1,
		Values:    []int64{w.Metrics.Get("messages"), slowest},
		Absent:    []bool{false, !any},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// slowestRead is the longest time from a read's first send to its answer; false when no read was answered.
func slowestRead(o Outcome) (int64, bool) {
	slowest := int64(0)
	for _, r := range o.Reads {
		slowest = max(slowest, r.DoneAt-r.SentAt)
	}
	return slowest, len(o.Reads) > 0
}
