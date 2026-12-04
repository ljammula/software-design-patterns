package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 8001
	seedsPerPoint = 3
	putsPerKey    = 3
	lookups       = 200
	pageBytes     = 4096

	// the claim: every indexed lookup reads one page, and at the largest log the bare log reads at least this many times as many
	minRatio = 10
)

// paramKeys is the number of distinct keys, and so the size of the log: three records for each.
const paramKeys = "keys"

var keySweep = []int64{10, 100, 1000, 8000}

// Comparison is the hash index with compaction against the bare log, over four log sizes.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "bare append-only log, scanned back from its end",
		With:    "hash index from key to position, with compaction",
		Distribution: "No faults. Each case writes three records for every key: one for " +
			"each key in random order, " +
			"then two more drawn uniformly, so the log holds 30, 300, 3000 or 24000 records. " +
			"It then looks up 200 keys drawn uniformly from the keys. " +
			"A record is 40 bytes and a page 4096 bytes, so 102 " +
			"records fit on a page. " +
			"The log's last page is held in memory until it fills, and " +
			"the whole log is written out before the lookups. " +
			"The bare log reads pages from the newest backwards and stops at " +
			"the first record of the key, " +
			"the kindest scan that has no index. " +
			"The index names the record's position, so a lookup reads one page. " +
			"An index entry counts 24 bytes: the key, a position and the " +
			"table's overhead, 8 bytes each. " +
			"Compaction is part of the indexed arm: it rewrites the live records " +
			"into a new log once " +
			"the log holds twice the records it needs. " +
			"Counted: the lookups' page reads; the index's memory; every page " +
			"compaction reads; and every byte written over the whole run, " +
			"compaction's included, which is the pages ever allocated times 4096, " +
			"since old pages are never freed or reused. " +
			"The lookups' page reads leave out compaction's. Each size runs with three seeds.",
		Metrics: []compare.Metric{
			{Name: "page_reads_per_1000_lookups", Unit: "pages", Better: "lower"},
			{Name: "index_memory_bytes", Unit: "bytes", Better: "lower"},
			{Name: "compaction_page_reads", Unit: "pages", Better: "lower"},
			{Name: "bytes_written_per_1000_stored", Unit: "bytes", Better: "lower"},
		},
		Cases:  cases,
		Run:    runCase,
		Claim:  claim(cases),
		Params: []compare.ParamSweep{{Name: paramKeys}},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, k := range keySweep {
		for s := 0; s < seedsPerPoint; s++ {
			seed := uint64(firstSeed + len(cases))
			id := fmt.Sprintf("k%05d-s%d", k, s+1)
			cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{{Name: paramKeys, Value: k}}})
		}
	}
	return cases
}

func runCase(c compare.Case, with bool) compare.Arm {
	keys, _ := c.Param(paramKeys)
	if keys < 1 {
		return compare.Arm{Err: "hash_index_log: a case needs at least one key"}
	}
	w := sim.NewWorld(c.Seed, sim.Options{})
	work, err := Draw(w.Stream("workload"), int(keys), int(keys)*putsPerKey, lookups)
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	out, err := Run(w.Disk("log"), w.Log, Config{Indexed: with, PageBytes: pageBytes, Work: work})
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	return compare.Arm{
		Correct:   out.Wrong == 0,
		Acked:     int64(out.Puts),
		Attempted: int64(out.Puts),
		Values:    []int64{PerThousandLookups(out), out.IndexBytes, out.CompactReads, PerThousandStored(out)},
		Events:    w.Processed(),
	}
}

// claim states the bound: the indexed arm read exactly one page per lookup in every case, and in the
// cases with the most keys the bare log read at least minRatio times as many pages. The index's memory is
// reported at the same size and is not claimed to be small.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		onePage, bigCases, bigEnough, indexKB := 0, 0, 0, int64(0)
		top := topKeys(cases)
		for i := range with {
			if with[i].Values[0] == 1000 {
				onePage++
			}
			if keys, _ := cases[i].Param(paramKeys); keys == top {
				bigCases++
				indexKB = with[i].Values[1] / 1024
				if without[i].Values[0] >= minRatio*with[i].Values[0] {
					bigEnough++
				}
			}
		}
		ok := len(with) > 0 && len(with) == len(cases) && len(without) == len(with) && onePage == len(with) && bigCases > 0 && bigEnough == bigCases
		return ok, fmt.Sprintf(
			"The indexed arm read exactly one page per lookup in %d of %d cases. "+
				"With %d keys the bare log read at least %d times as "+
				"many pages in %d of %d cases. "+
				"The index held about %d KB at that size, which is not "+
				"claimed to be small.",
			onePage, len(with), top, minRatio, bigEnough, bigCases, indexKB)
	}
}

func topKeys(cases []compare.Case) int64 {
	top := int64(0)
	for _, c := range cases {
		if keys, _ := c.Param(paramKeys); keys > top {
			top = keys
		}
	}
	return top
}
