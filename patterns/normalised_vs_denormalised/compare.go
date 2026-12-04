package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 5001
	seedsPerPoint = 3
	singers       = 6
	entries       = 300

	heldFrom = 1000 // the claim: the copy costs fewer operations from this many views per rename
	lostAt   = 10   // and more at this many
)

// paramViews is the number of register pages shown for each rename.
const paramViews = "views_per_rename"

var viewSweep = []int64{lostAt, 1000, 100000}

// Comparison is the copied name against the singer number, over a sweep of views per rename.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "singer number in each entry, name looked up",
		With:    "name copied into each entry",
		Distribution: "No faults. Each case has 6 singers and 300 entries, " +
			"each entry owned by a singer drawn so that every singer has at least one, " +
			"and shows pages of 4 consecutive entries from a uniform start. " +
			"One uniformly drawn singer changes name after half the pages. " +
			"The pages per rename are 10, 1000 or 100000, " +
			"each with three seeds, which change the entries, the pages and the singer. " +
			"Every page view reads the singer pages it needs from " +
			"the disk again: there is no cache.",
		Metrics: []compare.Metric{
			{Name: "reads_per_1000_views", Unit: "reads", Better: "lower"},
			{Name: "writes_per_rename", Unit: "writes", Better: "lower"},
			{Name: "total_storage_ops", Unit: "operations", Better: "lower"},
		},
		Cases:  cases,
		Run:    runCase,
		Claim:  claim(cases),
		Params: []compare.ParamSweep{{Name: paramViews, ClaimMetric: "total_storage_ops"}},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, v := range viewSweep {
		for s := 0; s < seedsPerPoint; s++ {
			seed := uint64(firstSeed + len(cases))
			id := fmt.Sprintf("v%06d-s%d", v, s+1)
			cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{{Name: paramViews, Value: v}}})
		}
	}
	return cases
}

func runCase(c compare.Case, with bool) compare.Arm {
	views, _ := c.Param(paramViews)
	w := sim.NewWorld(c.Seed, sim.Options{})
	work := Draw(w.Stream("workload"), singers, entries, int(views))
	out, err := Run(w.Disk("register"), w.Log, Config{Copy: with, Work: work})
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	return compare.Arm{
		Correct:   out.Stale == 0,
		Acked:     int64(out.Views),
		Attempted: views,
		Values:    []int64{out.ViewReads * 1000 / int64(out.Views), out.RenameWrites, out.Ops()},
		Events:    w.Processed(),
	}
}

// tally counts, over the cases, where the copy cost fewer operations in total and where more.
type tally struct {
	heldCases, heldFewer int // cases with at least heldFrom views per rename: all, and those where the copy was cheaper
	lostCases, lostMore  int // cases with lostAt views per rename: all, and those where the copy cost more
	copyOps, plainOps    int64
}

func count(cases []compare.Case, without, with []compare.Arm) tally {
	var t tally
	for i, c := range cases {
		views, _ := c.Param(paramViews)
		plain, copied := without[i].Values[2], with[i].Values[2]
		switch {
		case views >= heldFrom:
			t.heldCases++
			if copied < plain {
				t.heldFewer++
			}
			t.copyOps, t.plainOps = max(t.copyOps, copied), max(t.plainOps, plain)
		case views == lostAt:
			t.lostCases++
			if copied > plain {
				t.lostMore++
			}
		}
	}
	return t
}

// claim states the bound: the copy costs fewer storage operations in total at 1000 or more views per
// rename, and more at 10.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		t := count(cases, without, with)
		ok := t.heldCases > 0 && t.heldFewer == t.heldCases && t.lostCases > 0 && t.lostMore == t.lostCases
		return ok, fmt.Sprintf(
			"With the name copied, total storage operations were lower in %d of %d cases "+
				"with %d or more views per rename, and higher in %d of %d "+
				"cases with %d views per rename.",
			t.heldFewer, t.heldCases, heldFrom, t.lostMore, t.lostCases, lostAt)
	}
}
