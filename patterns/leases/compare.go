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
	runUntilMs     = 4000

	cutPerThousand  = 800 // a fault case cuts the display off with this probability
	slowPerThousand = 700 // a fault case slows the display's clock with this probability
	minCutMs        = 100
	maxCutMs        = 400
	minSlow         = 20  // per thousand
	maxSlow         = 120 // per thousand
	writeFirstMs    = 225
	writeStepMs     = 100
	writeSlots      = 6
	cutLeadMs       = 10 // the cut starts this long before the change is sent
	leaseAllowance  = 150
)

// Param names: when the inspector sends the change, how long the display is cut off (0: not at all), and how many
// ms in every thousand the display's clock loses (0: none).
const (
	paramWriteAt = "change_sent_ms"
	paramCut     = "cut_ms"
	paramSlow    = "display_clock_slow_per_thousand"
)

// allowances are the extra waits the server may add to a lease, from none to as long as the largest slow clock.
var allowances = []int64{0, 50, 100, 150}

// Correct is the one invariant: a read that starts after the inspector got its answer, and is answered, shows the new
// limit or a newer one. When the answer never came, or the read got no answer, the guarantee does not apply.
func Correct(o Outcome) bool {
	_, stale, _ := AfterAck(o)
	return stale == 0
}

// progress counts the operations that finished, out of the change and every read, so an arm that passes by
// refusing to answer shows up.
func progress(o Outcome) int64 {
	n := int64(0)
	if o.AckAt > 0 {
		n++
	}
	for _, r := range o.Reads {
		if r.Done {
			n++
		}
	}
	return n
}

// Comparison is leases against a copy that stays until the server says to drop it.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "the display keeps its copy until told to drop it",
		With: "the server leases the copy for 1000 ms and waits for the " +
			"lease to run out, plus 150 ms",
		Distribution: "The inspector sends the change at 225, 325, 425, 525, 625 or " +
			"725 ms, chosen evenly, in every case. " +
			"In each fault case the display is cut off from the server with probability 0.8, " +
			"from 10 ms before the change for a uniform 100 to 400 ms, " +
			"and its clock loses time with probability 0.7, by a uniform 20 " +
			"to 120 ms in every 1000 " +
			"(far worse than real hardware, so that a short run shows the effect). " +
			"A case that draws neither, probability 0.06, gets the cut-off, " +
			"so every fault case has at least one fault. " +
			"Messages take 1 to 10 ms. The display looks at its copy " +
			"every 50 ms from 0 to 3000 ms. " +
			"The ten no-fault cases have neither fault. " +
			"The grid beneath the table shows the server's extra wait from 0 to 150 ms.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "ms_to_answer_change", Unit: "ms", Better: "lower"},
		},
		Cases: drawCases(),
		Run:   runCase,
		Sweep: &compare.Sweep{
			Params: []compare.SweepParam{{Name: "extra_wait_ms", Values: allowances}},
			Run:    runSweepCell,
		},
	}
}

func runSweepCell(values []int64, c compare.Case) compare.Arm {
	return armWith(c, Config{Lease: true, AllowanceMs: values[0]}, 0)
}

// drawCases builds the 40 cases. Every draw comes from the case's own seed, in a fixed order.
func drawCases() []compare.Case {
	cases := make([]compare.Case, caseCount)
	for i := range cases {
		seed := uint64(firstSeed + i)
		fault := i < faultCaseCount
		cases[i] = compare.Case{ID: fmt.Sprintf("l%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	writeAt := int64(writeFirstMs + writeStepMs*r.Pick(writeSlots))
	cut, slow := r.PerThousand(cutPerThousand), r.PerThousand(slowPerThousand)
	cutMs, slowBy := r.Between(minCutMs, maxCutMs), r.Between(minSlow, maxSlow)
	if fault && !cut && !slow {
		cut = true // a fault case always carries a fault
	}
	if !fault || !cut {
		cutMs = 0
	}
	if !fault || !slow {
		slowBy = 0
	}
	return []compare.Param{{Name: paramWriteAt, Value: writeAt}, {Name: paramCut, Value: cutMs}, {Name: paramSlow, Value: slowBy}}
}

// caseFaults turns a case's drawn cut into a partition between the server and the display.
func caseFaults(c compare.Case) []sim.Fault {
	writeAt, _ := c.Param(paramWriteAt)
	if ms, _ := c.Param(paramCut); ms != 0 {
		return []sim.Fault{sim.Partition(server, display, writeAt-cutLeadMs, writeAt-cutLeadMs+ms)}
	}
	return nil
}

// caseScenario is the change time and the display's clock error a case drew.
func caseScenario(c compare.Case) Scenario {
	writeAt, _ := c.Param(paramWriteAt)
	slow, _ := c.Param(paramSlow)
	return Scenario{WriteAt: writeAt, SlowPerThousand: slow}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := Config{}
	if with {
		cfg = Config{Lease: true, AllowanceMs: leaseAllowance}
	}
	return armWith(c, cfg, maxEvents)
}

// armWith runs one case with the given configuration.
func armWith(c compare.Case, cfg Config, maxEvents int64) compare.Arm {
	out, w := Simulate(c.Seed, cfg, caseScenario(c), caseFaults(c), runUntilMs, maxEvents)
	arm := compare.Arm{
		Correct:   Correct(*out),
		Acked:     progress(*out),
		Attempted: int64(len(out.Reads)) + 1,
		Values:    []int64{w.Metrics.Get("messages"), out.AckAt - out.SentAt},
		Absent:    []bool{false, out.AckAt == 0},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
