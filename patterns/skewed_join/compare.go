package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 6001
	seedsPerPoint = 2
	books         = 200
	loans         = 400
	hotFloor      = 40 // the claim: from this many hot loans in a hundred the salted arm must be strictly lighter
)

var (
	skewSweep   = []int64{0, 40, 60, 90} // loans in every hundred that borrow the one popular book
	workerSweep = []int64{4, 8, 16}
)

// Param names: the hot share of the loans, and the workers.
const (
	paramSkew    = "hot_loans_per_hundred"
	paramWorkers = "workers"
)

// Comparison is plain hashing against salting over a sweep of skew and worker count.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "hash every record to the worker its key picks",
		With:    "find hot keys by sampling, deal their loans out, copy their book records",
		Distribution: "No faults. Each case joins 200 book records, one per book, with " +
			"400 loan records. " +
			"In each loan the book is the one popular book with probability 0, 40, " +
			"60 or 90 in a hundred, " +
			"and otherwise any book drawn evenly. " +
			"The workers are 4, 8 or 16. All twelve pairs run with two seeds. " +
			"The network keeps messages in order. " +
			"The salted arm looks at every fourth loan, and treats a book as hot " +
			"when its estimated loans are more than the loans divided by the workers. " +
			"Records received counts book records and loan records together, " +
			"copies included. Records sent counts every record the input sends. " +
			"Both arms are checked against a join of every pair. " +
			"With no popular book nothing is hot, so the arms behave alike.",
		Metrics: []compare.Metric{
			{Name: "max_worker_load", Unit: "records", Better: "lower"},
			{Name: "records_sent", Unit: "records", Better: "lower"},
			{Name: "extra_book_copies", Unit: "records", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim(cases),
		Params: []compare.ParamSweep{
			{Name: paramSkew, ClaimMetric: "max_worker_load"},
			{Name: paramWorkers, ClaimMetric: "records_sent"},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, s := range skewSweep {
		for _, wk := range workerSweep {
			for i := 0; i < seedsPerPoint; i++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("h%02d-w%02d-%d", s, wk, i+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramSkew, Value: s}, {Name: paramWorkers, Value: wk},
				}})
			}
		}
	}
	return cases
}

func configFor(c compare.Case, with bool) Config {
	skew, _ := c.Param(paramSkew)
	wk, _ := c.Param(paramWorkers)
	return Config{Seed: c.Seed, Books: books, Loans: loans, HotPerHund: skew, Workers: int(wk), Salt: with}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap. The arm is correct when every worker
// finished and the rows are the rows of a join of every pair.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := configFor(c, with)
	out, w := Scenario(cfg, maxEvents)
	bk, ln := Inputs(sim.NewWorld(cfg.Seed, sim.Options{}).Stream("workload"), cfg)
	want := AllPairs(bk, ln)
	arm := compare.Arm{
		Correct:   out.Finished == cfg.Workers && SamePairs(out.Pairs, want),
		Acked:     int64(len(out.Pairs)),
		Attempted: int64(len(want)),
		Values:    []int64{slices.Max(out.Load), out.Sent, out.Replicated},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// tally is what the claim counts over the sweep.
type tally struct {
	cases, correct   int // cases where both arms produced the right rows
	notHeavier       int // cases where the salted arm's busiest worker held no more than the plain arm's
	skewedCases      int // cases with at least hotFloor hot loans in a hundred
	strictlyLighter  int // of those, cases where it held strictly fewer
	copies, ties     int // extra book copies sent in all; cases where the two arms held the same
	worstPerThousand int64
}

func count(cases []compare.Case, without, with []compare.Arm) tally {
	var t tally
	for i, c := range cases {
		t.cases++
		if without[i].Correct && with[i].Correct {
			t.correct++
		}
		w0, w1 := without[i].Values[0], with[i].Values[0]
		if w1 <= w0 {
			t.notHeavier++
		}
		if w1 == w0 {
			t.ties++
		}
		if skew, _ := c.Param(paramSkew); skew >= hotFloor {
			t.skewedCases++
			if w1 < w0 {
				t.strictlyLighter++
			}
			t.worstPerThousand = max(t.worstPerThousand, w1*1000/w0)
		}
		t.copies += int(with[i].Values[2])
	}
	return t
}

// claim states the bound: both arms give the right rows, the salted arm's busiest worker never holds more records
// than the plain arm's, and holds strictly fewer in every case where the popular book has hotFloor loans in a hundred.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		t := count(cases, without, with)
		ok := t.cases > 0 && t.correct == t.cases && t.notHeavier == t.cases && t.strictlyLighter == t.skewedCases
		return ok, "Both arms returned the right rows in " + strconv.Itoa(t.correct) + " of " + strconv.Itoa(t.cases) + " cases. " +
			"The salted arm's busiest worker held no more records than the plain arm's in " + strconv.Itoa(t.notHeavier) + " cases, " +
			"and strictly fewer in " + strconv.Itoa(t.strictlyLighter) + " of the " + strconv.Itoa(t.skewedCases) +
			" cases with 40 or more hot loans in a hundred (worst: " + strconv.FormatInt(t.worstPerThousand, 10) +
			" per thousand of the plain arm's). The arms tied in " + strconv.Itoa(t.ties) + " cases. " +
			"Salting sent " + strconv.Itoa(t.copies) + " extra copies of book records in all."
	}
}
