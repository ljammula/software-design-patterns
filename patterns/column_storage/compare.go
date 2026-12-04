package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 10001
	seedsPerPoint = 2
	rowCount      = 12000
	fetches       = 20
	pageBytes     = 4096
)

// Param names: the numbers in each row, and the share of the table the aggregate covers, per thousand rows.
const (
	paramCols  = "columns"
	paramShare = "share_per_thousand"
)

var (
	colsSweep  = []int64{4, 12, 32}
	shareSweep = []int64{50, 300, 1000}
)

// Comparison is column storage against whole rows in pages, over three table widths and three
// shares of the table that the aggregate covers.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "whole rows packed in pages",
		With:    "a file for each column, repeated values stored as runs",
		Distribution: "No faults. Each case has 12000 rows of 4, 12 or 32 " +
			"numbers of 4 bytes. " +
			"In every fourth column the value is the row number divided by 8, " +
			"in the next it is the row number modulo 8, and in the rest " +
			"it is drawn uniformly from a million. " +
			"A page is 4096 bytes. The aggregate adds up the last column, " +
			"which is drawn from a million and does not compress, " +
			"over a run of consecutive rows holding 50, 300 or 1000 in every thousand rows, " +
			"starting at a uniform row. The fetch reads 20 whole rows drawn uniformly. " +
			"Memory holds the first row of each column page, " +
			"so a read goes straight to the one page that holds a row. " +
			"A column is stored as runs when that takes fewer bytes than its plain numbers. " +
			"Every combination runs with two seeds. " +
			"Bytes read count whole pages. There is no cache.",
		Metrics: []compare.Metric{
			{Name: "aggregate_bytes_read", Unit: "bytes", Better: "lower"},
			{Name: "whole_row_fetch_bytes_read", Unit: "bytes", Better: "lower"},
			{Name: "bytes_stored_on_disk", Unit: "bytes", Better: "lower"},
		},
		Cases:  cases,
		Run:    runCase,
		Claim:  claim,
		Params: []compare.ParamSweep{{Name: paramCols}, {Name: paramShare}},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, c := range colsSweep {
		for _, s := range shareSweep {
			for k := 0; k < seedsPerPoint; k++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("c%02d-s%04d-k%d", c, s, k+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramCols, Value: c}, {Name: paramShare, Value: s},
				}})
			}
		}
	}
	return cases
}

func runCase(c compare.Case, with bool) compare.Arm {
	cols, _ := c.Param(paramCols)
	share, _ := c.Param(paramShare)
	if cols < 1 || share < 1 || share > 1000 {
		return compare.Arm{Err: "column_storage: a case needs columns and a share from 1 to 1000"}
	}
	w := sim.NewWorld(c.Seed, sim.Options{})
	t := Draw(w.Stream("workload"), rowCount, int(cols))
	q := DrawQuery(w.Stream("workload"), t, share, fetches)
	out, err := Run(w.Disk("table"), w.Log, Config{Column: with, PageBytes: pageBytes, Table: t, Query: q})
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	return compare.Arm{
		Correct:   out.Wrong == 0,
		Acked:     2,
		Attempted: 2,
		Values:    []int64{out.AggBytes, out.FetchBytes, out.StoredBytes},
		Events:    w.Processed(),
	}
}

// claim states the bound: the aggregate read fewer bytes with column storage in every case, and
// fetching whole rows read more. Bytes stored are reported and are not claimed to be lower.
func claim(without, with []compare.Arm) (bool, string) {
	fewer, more := 0, 0
	for i := range without {
		if with[i].Values[0] < without[i].Values[0] {
			fewer++
		}
		if with[i].Values[1] > without[i].Values[1] {
			more++
		}
	}
	ok := len(without) > 0 && fewer == len(without) && more == len(without)
	return ok, fmt.Sprintf(
		"Column storage read fewer bytes to add up one column in %d of %d cases, "+
			"and more bytes to fetch whole rows in %d of %d cases. "+
			"Bytes stored are reported and not claimed to be lower.",
		fewer, len(without), more, len(without))
}
