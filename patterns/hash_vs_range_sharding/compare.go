package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 3001
	seedsPerPoint = 2

	// Bounds the claim states; the claim counts the cases that meet them, it never reads a stored result.
	hashEvenBound    = 1300 // hashing keeps the busiest desk within this many per thousand of an even share
	rangeHotBound    = 2000 // a sequential burst puts at least this many per thousand on one range desk
	rangeScanMaximum = 200  // a scan of ScanWidth numbers crosses at most one range boundary: 2 desks
	hashScanShare    = 90   // hashing makes a scan visit at least this many percent of the desks
)

var (
	patternSweep = []int64{KeysRandom, KeysSequential, KeysClustered}
	scanSweep    = []int64{0, 20, 100} // scans per thousand check-ins
	shardSweep   = []int64{4, 8, 16}
)

// Param names: how the numbers are spread, scans per thousand check-ins, and desks.
const (
	paramPattern = "key_pattern"
	paramScans   = "scans_per_thousand"
	paramShards  = "desks"
)

// Comparison is hash sharding against range sharding over key patterns, scan shares and desk counts.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "range sharding",
		With:    "hash sharding",
		Distribution: "No faults. Each case checks in 4000 wristband numbers out of 65536 " +
			"and makes scans of 100 numbers in a row at random places. " +
			"The key pattern is 0 for numbers drawn uniformly, 1 for one " +
			"run of consecutive numbers, " +
			"or 2 for four runs of 1000 at random places. " +
			"Scans are 0, 20 or 100 per thousand check-ins, that is 0, " +
			"80 or 400 scans. " +
			"There are 4, 8 or 16 desks. " +
			"Each of the 27 combinations runs with two seeds, which move every " +
			"run and change the hash.",
		Metrics: []compare.Metric{
			{Name: "busiest_desk_per_thousand_of_even_share", Unit: "per thousand", Better: "lower"},
			{Name: "desks_asked_per_scan_in_hundredths", Unit: "hundredths", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim(cases),
		Params: []compare.ParamSweep{
			{Name: paramPattern, ClaimMetric: "busiest_desk_per_thousand_of_even_share"},
			{Name: paramScans, ClaimMetric: "desks_asked_per_scan_in_hundredths"},
			{Name: paramShards, ClaimMetric: "busiest_desk_per_thousand_of_even_share"},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, p := range patternSweep {
		for _, s := range scanSweep {
			for _, n := range shardSweep {
				for k := 0; k < seedsPerPoint; k++ {
					id := fmt.Sprintf("k%d-s%03d-d%02d-%d", p, s, n, k+1)
					cases = append(cases, compare.Case{ID: id, Seed: uint64(firstSeed + len(cases)), Params: []compare.Param{
						{Name: paramPattern, Value: p}, {Name: paramScans, Value: s}, {Name: paramShards, Value: n},
					}})
				}
			}
		}
	}
	return cases
}

func configFor(c compare.Case, hash bool) Config {
	p, _ := c.Param(paramPattern)
	s, _ := c.Param(paramScans)
	n, _ := c.Param(paramShards)
	return Config{Seed: c.Seed, Shards: int(n), Hash: hash, Pattern: int(p), Scans: Checkins * int(s) / 1000}
}

func runCase(c compare.Case, hash bool) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{})
	cfg := configFor(c, hash)
	out, err := Run(w.Log, w.Stream("workload"), cfg)
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	hundredths, scanned := out.RequestsPerScanHundredths()
	return compare.Arm{
		Correct:   true,
		Acked:     int64(out.Checkins),
		Attempted: int64(out.Checkins),
		Values:    []int64{out.BusiestPerThousand(cfg.Shards), hundredths},
		Absent:    []bool{false, !scanned},
		Events:    w.Processed(),
	}
}

// tally is what the claim counts over the sweep.
type tally struct {
	hashCases, hashEven        int   // every case: hashing within hashEvenBound
	seqCases, seqHot           int   // sequential cases: the range arm at or over rangeHotBound
	scanCases, rangeNarrow     int   // cases with scans: the range arm at most rangeScanMaximum
	hashWide                   int   // cases with scans: the hash arm at or over hashScanShare percent of the desks
	randomCases, hashBehind    int   // random-key cases: hashing's busiest desk above the range arm's
	worstHash, worstRangeBurst int64 // largest hash load; smallest range load over sequential cases
}

func count(cases []compare.Case, without, with []compare.Arm) tally {
	t := tally{worstRangeBurst: 1 << 40}
	for i, c := range cases {
		p, _ := c.Param(paramPattern)
		n, _ := c.Param(paramShards)
		rangeLoad, hashLoad := without[i].Values[0], with[i].Values[0]
		t.hashCases++
		if hashLoad <= hashEvenBound {
			t.hashEven++
		}
		t.worstHash = max(t.worstHash, hashLoad)
		switch p {
		case KeysSequential:
			t.seqCases++
			if rangeLoad >= rangeHotBound {
				t.seqHot++
			}
			t.worstRangeBurst = min(t.worstRangeBurst, rangeLoad)
		case KeysRandom:
			t.randomCases++
			if hashLoad > rangeLoad {
				t.hashBehind++
			}
		}
		if without[i].Absent[1] || with[i].Absent[1] {
			continue
		}
		t.scanCases++
		if without[i].Values[1] <= rangeScanMaximum {
			t.rangeNarrow++
		}
		if with[i].Values[1] >= n*hashScanShare {
			t.hashWide++
		}
	}
	return t
}

// claim states the bound: hashing keeps the busiest desk near an even share in every case and range
// sharding does not under a sequential burst, while a scan visits at most two range desks and almost every
// hash desk. It also reports where hashing loses.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		t := count(cases, without, with)
		ok := t.hashEven == t.hashCases && t.seqCases > 0 && t.seqHot == t.seqCases &&
			t.scanCases > 0 && t.rangeNarrow == t.scanCases && t.hashWide == t.scanCases
		return ok, fmt.Sprintf(
			"Hashing kept the busiest desk within %d per thousand of an even "+
				"share in %d of %d cases (worst %d). "+
				"Range sharding put at least %d per thousand on one desk in "+
				"%d of %d sequential cases (least %d). "+
				"A scan visited at most 2 desks under ranges in %d of "+
				"%d cases with scans, "+
				"and at least %d percent of the desks under hashing in %d "+
				"of those %d. "+
				"With uniformly random numbers the busiest hash desk carried more than the "+
				"busiest range desk in %d of %d cases.",
			hashEvenBound, t.hashEven, t.hashCases, t.worstHash,
			rangeHotBound, t.seqHot, t.seqCases, t.worstRangeBurst,
			t.rangeNarrow, t.scanCases, hashScanShare, t.hashWide, t.scanCases,
			t.hashBehind, t.randomCases)
	}
}
