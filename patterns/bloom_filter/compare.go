package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 9001
	seedsPerPoint = 2
	runs          = 8
	perRun        = 1000
	lookups       = 600
	pageBytes     = 4096

	// the claim: at this many bits for each key or more, at most this many wasted reads per thousand empty checks
	claimBits = 8
	maxFalse  = 50
	minNoisy  = 900 // and with no filter at least this many
)

// Param names: the filter's bits for each key, and the stored keys among every thousand lookups.
const (
	paramBits = "bits_per_key"
	paramHits = "hits_per_thousand"
)

var (
	bitsSweep = []int64{2, 8, 16}
	hitsSweep = []int64{0, 500, 1000}
)

// Comparison is a Bloom filter for each run against reading the run's page every time, over three filter
// sizes and three shares of lookups that find their key.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "read each run's page that could hold the key",
		With:    "a Bloom filter for each run, asked before its page is read",
		Distribution: "No faults. Each case stores 8 runs of 1000 keys, " +
			"drawn at random from 2 to the power 48 without repeats and sorted. " +
			"A record is 40 bytes and a page 4096 bytes. " +
			"Memory holds the first key of each page, so a lookup of " +
			"a key reads at most one page of a run. " +
			"A case makes 600 lookups in random order: 0, 300 or 600 " +
			"of them ask for stored keys, " +
			"drawn uniformly from the stored keys, and the rest ask for keys " +
			"that were never stored. " +
			"A lookup asks the runs from the newest and stops at the " +
			"first one that holds the key. " +
			"The filter has 2, 8 or 16 bits for each key, " +
			"and a number of hash functions equal to 0.7 times that, " +
			"rounded down and at least one. " +
			"Every combination runs with two seeds. " +
			"An empty check is a run that lacks the key and that " +
			"the first keys in memory do not rule out; " +
			"runs they rule out are left out of the empty checks. " +
			"Pages read per 1000 empty checks is the false-positive rate of the filter. " +
			"Not counted: the reads and writes that built the runs, " +
			"and the time to compute a hash.",
		Metrics: []compare.Metric{
			{Name: "page_reads_per_1000_lookups", Unit: "pages", Better: "lower"},
			{Name: "filter_memory_bytes", Unit: "bytes", Better: "lower"},
			{Name: "pages_read_per_1000_empty_checks", Unit: "pages", Better: "lower"},
		},
		Cases:  cases,
		Run:    runCase,
		Claim:  claim(cases),
		Params: []compare.ParamSweep{{Name: paramBits}, {Name: paramHits}},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, b := range bitsSweep {
		for _, h := range hitsSweep {
			for s := 0; s < seedsPerPoint; s++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("b%02d-h%04d-s%d", b, h, s+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramBits, Value: b}, {Name: paramHits, Value: h},
				}})
			}
		}
	}
	return cases
}

func runCase(c compare.Case, with bool) compare.Arm {
	bits, _ := c.Param(paramBits)
	hits, _ := c.Param(paramHits)
	w := sim.NewWorld(c.Seed, sim.Options{})
	work := Draw(w.Stream("workload"), runs, perRun, lookups, hits)
	out, err := Run(w.Disk("drawers"), w.Log, Config{Bloom: with, BitsPerKey: int(bits), PageBytes: pageBytes, Work: work})
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	return compare.Arm{
		Correct:   out.Wrong == 0,
		Acked:     int64(out.Lookups),
		Attempted: int64(out.Lookups),
		Values:    []int64{PerThousandLookups(out), out.FilterBytes, FalsePositivePerThousand(out)},
		Events:    w.Processed(),
	}
}

// claim states the bound: the filter read fewer pages than no filter in every case, and from claimBits bits
// for each key it wasted at most maxFalse reads per thousand empty checks where no filter wasted at least minNoisy.
// The filters' memory is reported and is not claimed to be small.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		fewer, sized, sizedOK, worst := 0, 0, 0, int64(0)
		for i := range with {
			if with[i].Values[0] < without[i].Values[0] {
				fewer++
			}
			if bits, _ := cases[i].Param(paramBits); bits >= claimBits {
				sized++
				worst = max(worst, with[i].Values[2])
				if with[i].Values[2] <= maxFalse && without[i].Values[2] >= minNoisy {
					sizedOK++
				}
			}
		}
		ok := len(with) > 0 && len(with) == len(cases) && len(without) == len(with) && fewer == len(with) && sized > 0 && sizedOK == sized
		return ok, fmt.Sprintf(
			"With a filter the lookups read fewer pages in %d of %d cases. "+
				"From %d bits for each key, %d of %d cases wasted at "+
				"most %d reads per "+
				"thousand empty checks, the most being %d, where no filter wasted at least %d. "+
				"The filters' memory is not claimed to be small.",
			fewer, len(with), claimBits, sizedOK, sized, maxFalse, worst, minNoisy)
	}
}
