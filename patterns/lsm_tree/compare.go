package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed = 6001
	keyspace  = 2000
	puts      = 4000
	lookups   = 500
)

// Param names: the page size in KB, the keys the memtable holds, and the value size in bytes.
const (
	paramPageKB   = "page_kb"
	paramMemtable = "memtable_keys"
	paramValue    = "value_bytes"
)

var (
	pageSweep     = []int64{4, 16, 32}
	memtableSweep = []int64{64, 256, 1024}
	valueSweep    = []int64{32, 128, 256}
)

// Comparison is the LSM tree against a B-tree with a log, over every page size, memtable size and value size tried.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "B-tree changed in place, with a log",
		With:    "LSM tree: memtable, sorted runs, merging",
		Distribution: "No faults. Each case puts 4000 keys drawn uniformly from 2000, " +
			"then looks up 500 keys drawn from the puts. Keys are 8 bytes. " +
			"The page is 4, 16 or 32 KB, the memtable " +
			"holds 64, 256 or 1024 keys, " +
			"and the value is 32, 128 or 256 bytes; all " +
			"27 combinations run once, each with its own seed.  " +
			"Bytes written count every byte sent to the disk in whole pages: " +
			"the B-tree's leaf and directory pages, the LSM tree's run pages, " +
			"the manifest page or pages written and synced at each flush and merge, " +
			"and each put's log record in both arms, " +
			"counted as the record alone, with no block padding. " +
			"Not counted: reads made by merging, time, a Bloom filter (neither arm has one), " +
			"and B-tree checkpoints. The B-tree's directory is cached in memory, " +
			"so a lookup reads one page.",
		Metrics: []compare.Metric{
			{Name: "disk_bytes_written_per_1000_stored", Unit: "bytes", Better: "lower"},
			{Name: "pages_read_per_1000_lookups", Unit: "pages", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim,
		Params: []compare.ParamSweep{
			{Name: paramPageKB}, {Name: paramMemtable}, {Name: paramValue},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, p := range pageSweep {
		for _, m := range memtableSweep {
			for _, v := range valueSweep {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("p%02d-m%04d-v%03d", p, m, v)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramPageKB, Value: p}, {Name: paramMemtable, Value: m}, {Name: paramValue, Value: v},
				}})
			}
		}
	}
	return cases
}

func configFor(c compare.Case, w Workload, with bool) Config {
	p, _ := c.Param(paramPageKB)
	m, _ := c.Param(paramMemtable)
	v, _ := c.Param(paramValue)
	return Config{LSM: with, PageBytes: int(p) * 1024, ValueBytes: int(v), MemtableKeys: int(m), Work: w}
}

func runCase(c compare.Case, with bool) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{})
	out, err := Run(w.Disk("tree"), w.Log, configFor(c, Draw(w.Stream("workload"), keyspace, puts, lookups), with))
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	return compare.Arm{
		Correct:   out.Wrong == 0,
		Acked:     int64(out.Puts),
		Attempted: int64(out.Puts),
		Values:    []int64{PerThousandStored(out), PerThousandLookups(out)},
		Events:    w.Processed(),
	}
}

// claim states the bound: the LSM tree wrote fewer bytes per byte stored in every case. It also reports
// how many cases made the LSM tree read more pages per lookup, which it does not claim to improve.
func claim(without, with []compare.Arm) (bool, string) {
	fewer, readMore := 0, 0
	for i := range without {
		if with[i].Values[0] < without[i].Values[0] {
			fewer++
		}
		if with[i].Values[1] > without[i].Values[1] {
			readMore++
		}
	}
	ok := len(without) > 0 && fewer == len(without)
	return ok, fmt.Sprintf(
		"The LSM tree wrote fewer bytes to disk per byte stored in %d "+
			"of %d cases. "+
			"It read more pages per lookup in %d of %d cases, and that "+
			"is not claimed to improve.",
		fewer, len(without), readMore, len(without))
}
