package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 5001

	lagLo, lagHi        = 300, 400 // ms the warden's message to two posts is late in a fault case
	readFromMs          = 10       // fault cases start each read at a time drawn from this range after the write
	readToMs            = 120
	quietFromMs         = 150 // no-fault cases start reads this late, once the write has reached every post
	quietToMs           = 250
	slowPerThousand     = 700
	slowLo, slowHi      = 20, 30
	readerCount         = 3
	attemptedOperations = readerCount + 1
)

var readerNames = [readerCount]string{"hiker-a", "hiker-b", "hiker-c"}

// Param names: the two late posts, each reader's start time, and for each reader the post its links to are
// slow (0 when none is).
const (
	paramLateA = "late_post_1"
	paramLateB = "late_post_2"
)

func startParam(i int) string { return "start_" + readerNames[i] }
func slowParam(i int) string  { return "slow_post_" + readerNames[i] }

// Correct is the one invariant: the history of the write and the reads can be put in one order that
// respects real time and in which every read returns the latest value written before it.
func Correct(o Outcome) bool { return Linearizable(o.Ops) }

// progress counts the operations that returned, so an arm that stays correct by not answering shows up.
func progress(o Outcome) int64 {
	n := int64(0)
	for _, op := range o.Ops {
		if op.Done {
			n++
		}
	}
	return n
}

// Comparison is a quorum read with write-back against a quorum read without it.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "reads return the newest of two replies",
		With:    "reads store the newest value on two posts before they return",
		Distribution: "Each fault case delays the warden's message to two random posts of " +
			"three by 300 to 400 ms, " +
			"starts three reads at times drawn independently and uniformly from 10 to " +
			"120 ms after the write begins, " +
			"and, for each reader independently with probability 0.7, " +
			"slows that reader's links to one random post by 20 to 30 " +
			"ms each way. " +
			"The ten no-fault cases have no delays and start their reads 150 " +
			"to 250 ms after the write, " +
			"once it has reached every post.",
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
		cases[i] = compare.Case{ID: fmt.Sprintf("l%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws every value from the case's own seed, in a fixed order, whether or not the case uses it.
func drawParams(seed uint64, fault bool) []compare.Param {
	r := sim.NewWorld(seed, sim.Options{}).Stream("faults")
	order := []int64{1, 2, 3}
	r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	ps := []compare.Param{{Name: paramLateA}, {Name: paramLateB}}
	if fault {
		ps[0].Value, ps[1].Value = order[0], order[1]
	}
	from, to := int64(quietFromMs), int64(quietToMs)
	if fault {
		from, to = readFromMs, readToMs
	}
	for i := 0; i < readerCount; i++ {
		start := r.Between(from, to)
		slow, post := r.PerThousand(slowPerThousand), r.Between(1, posts)
		slowAt := int64(0)
		if fault && slow {
			slowAt = post
		}
		ps = append(ps, compare.Param{Name: startParam(i), Value: start}, compare.Param{Name: slowParam(i), Value: slowAt})
	}
	return ps
}

func paramValue(c compare.Case, name string) int64 {
	v, _ := c.Param(name)
	return v
}

// caseConfig is the run a case describes, with or without write-back.
func caseConfig(c compare.Case, writeBack bool) Config {
	cfg := Config{WriteBack: writeBack, WriteAt: 0}
	for i := 0; i < readerCount; i++ {
		cfg.Readers = append(cfg.Readers, Reader{Name: readerNames[i], At: paramValue(c, startParam(i))})
	}
	return cfg
}

// caseFaults turns the drawn parameters into delay faults.
func caseFaults(c compare.Case) []sim.Fault {
	var fs []sim.Fault
	for _, name := range []string{paramLateA, paramLateB} {
		if n := paramValue(c, name); n != 0 {
			fs = append(fs, sim.Delay(writerName, postName(int(n)), 0, runUntilMs, lagLo, lagHi))
		}
	}
	for i := 0; i < readerCount; i++ {
		if n := paramValue(c, slowParam(i)); n != 0 {
			p := postName(int(n))
			fs = append(fs,
				sim.Delay(readerNames[i], p, 0, runUntilMs, slowLo, slowHi),
				sim.Delay(p, readerNames[i], 0, runUntilMs, slowLo, slowHi))
		}
	}
	return fs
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
		Attempted: attemptedOperations,
		Values:    []int64{w.Metrics.Get("messages"), slowest},
		Absent:    []bool{false, !any},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// slowestRead is the longest time a finished read took; false when no read finished.
func slowestRead(o Outcome) (int64, bool) {
	slowest, any := int64(0), false
	for _, op := range o.Ops {
		if !op.Write && op.Done {
			slowest, any = max(slowest, op.End-op.Start), true
		}
	}
	return slowest, any
}
