package main

import (
	"fmt"
	"math/bits"
	"slices"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 4001
	seedsPerPoint = 2
	comparisonK   = 20 // the claim: comparisons are at most 20 (n+m) log2(n+m)
	memoryFactor  = 2  // the claim: records per worker are at most 2 (n+m) / workers + the largest key group
)

var (
	sizeSweep   = []int64{100, 400, 1600}
	workerSweep = []int64{1, 4, 16}
)

// Param names: records per side, and workers in the with arm.
const (
	paramN       = "records_per_side"
	paramWorkers = "workers"
)

// Comparison is shuffle and sort-merge against one worker comparing every pair, over a sweep of input size and worker count.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "one worker compares every pair",
		With:    "split by key, sort each share, merge",
		Distribution: "No faults. Each case joins two inputs of n records, " +
			"with n 100, 400 or 1600. " +
			"The left input holds each key from 0 to n-1 once; " +
			"the right input holds n records whose keys are drawn " +
			"uniformly from 0 to n-1, so some repeat. " +
			"The with arm splits the records over 1, 4 or " +
			"16 workers by a hash of the key; " +
			"the without arm always uses one worker, which holds the whole left input and " +
			"checks each right record against all of it. " +
			"All nine pairs of size and workers run with two seeds. " +
			"The network keeps messages in order. " +
			"Comparisons count every key comparison, in sorting, merging and nested checking. " +
			"Peak records are the records a worker holds at once; " +
			"results are written out as they are found. " +
			"The memory bound is observed over the drawn seeds, not " +
			"proved: it needs an even spread of keys. " +
			"The with arm holds more than the plain check at " +
			"one worker, because a shuffled worker " +
			"must hold both sides of its keys to sort them " +
			"while the plain check streams the right input; " +
			"at small n the plain check is cheap anyway, 10000 " +
			"comparisons at n of 100.",
		Metrics: []compare.Metric{
			{Name: "comparisons", Unit: "comparisons", Better: "lower"},
			{Name: "peak_records_per_worker", Unit: "records", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim(cases),
		Params: []compare.ParamSweep{
			{Name: paramN, ClaimMetric: "comparisons"},
			{Name: paramWorkers, ClaimMetric: "peak_records_per_worker"},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, n := range sizeSweep {
		for _, wk := range workerSweep {
			for i := 0; i < seedsPerPoint; i++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("n%04d-w%02d-%d", n, wk, i+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramN, Value: n}, {Name: paramWorkers, Value: wk},
				}})
			}
		}
	}
	return cases
}

func configFor(c compare.Case, with bool) Config {
	n, _ := c.Param(paramN)
	wk, _ := c.Param(paramWorkers)
	return Config{Seed: c.Seed, N: int(n), Workers: int(wk), Merge: with}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap. The arm is correct when its rows are
// the rows of a plain check of every pair.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := configFor(c, with)
	out, w := scenarioCapped(cfg, maxEvents)
	left, right := inputsOf(cfg)
	want := int64(len(allPairs(left, right)))
	arm := compare.Arm{
		Correct:   int(out.Finished) == workersIn(cfg) && SamePairs(out.Pairs, allPairs(left, right)),
		Acked:     int64(len(out.Pairs)),
		Attempted: want,
		Values:    []int64{out.Comparisons, slices.Max(out.PeakRecords)},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

func workersIn(cfg Config) int {
	if cfg.Merge {
		return cfg.Workers
	}
	return 1
}

// inputsOf rebuilds the case's two inputs: the world draws them first from its workload stream, so a
// fresh world with the same seed draws the same ones.
func inputsOf(cfg Config) (left, right []Rec) {
	return Inputs(sim.NewWorld(cfg.Seed, sim.Options{}).Stream("workload"), cfg.N)
}

// allPairs checks every left record against every right record: the plain definition of the join.
func allPairs(left, right []Rec) []Pair {
	var rows []Pair
	for _, l := range left {
		for _, r := range right {
			if l.Key == r.Key {
				rows = append(rows, Pair{Key: l.Key, Left: l.Val, Right: r.Val})
			}
		}
	}
	return rows
}

// comparisonBound is 20 (n+m) log2(n+m), the log taken as the bit length of n+m, which is never below log2.
func comparisonBound(total int64) int64 {
	return comparisonK * total * int64(bits.Len64(uint64(total)))
}

// memoryBound is 2 (n+m) / workers + the largest key group, rounded up.
func memoryBound(total, workers, group int64) int64 {
	return (memoryFactor*total+workers-1)/workers + group
}

// tally is what the claim counts over the sweep.
type tally struct {
	cases, withinComparisons, withinMemory int
	equalRows                              int   // cases where both arms produced the right rows
	cheaper                                int   // cases where the with arm made fewer comparisons
	holdsMore                              int   // cases where the with arm held more records per worker
	worstComparisons                       int64 // largest with comparisons per thousand of the bound
}

func count(cases []compare.Case, without, with []compare.Arm) tally {
	var t tally
	for i, c := range cases {
		cfg := configFor(c, true)
		left, right := inputsOf(cfg)
		total := int64(len(left) + len(right))
		t.cases++
		if with[i].Values[0] <= comparisonBound(total) {
			t.withinComparisons++
		}
		t.worstComparisons = max(t.worstComparisons, with[i].Values[0]*1000/comparisonBound(total))
		if with[i].Values[1] <= memoryBound(total, int64(cfg.Workers), LargestGroup(left, right)) {
			t.withinMemory++
		}
		if without[i].Correct && with[i].Correct {
			t.equalRows++
		}
		if with[i].Values[0] < without[i].Values[0] {
			t.cheaper++
		}
		if with[i].Values[1] > without[i].Values[1] {
			t.holdsMore++
		}
	}
	return t
}

// claim states the bounds: the with arm makes at most 20 (n+m) log2(n+m) comparisons and each worker holds at most
// 2 (n+m) / workers + the largest key group records, and both arms produce the same rows, in every case. It also
// reports the cases where the with arm holds more records per worker than the single worker did.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		t := count(cases, without, with)
		ok := t.cases > 0 && t.withinComparisons == t.cases && t.withinMemory == t.cases && t.equalRows == t.cases
		return ok, fmt.Sprintf(
			"The with arm made at most 20 (n+m) log2(n+m) comparisons "+
				"in %d of %d cases "+
				"(worst: %d per thousand of the bound), "+
				"and no worker held more than 2 (n+m) / workers "+
				"plus the largest key group records in %d of %d "+
				"cases. "+
				"Both arms produced the right rows in %d of %d cases. "+
				"The with arm made fewer comparisons in %d cases, "+
				"and held more records per worker than the single worker in %d.",
			t.withinComparisons, t.cases, t.worstComparisons, t.withinMemory, t.cases,
			t.equalRows, t.cases, t.cheaper, t.holdsMore)
	}
}
