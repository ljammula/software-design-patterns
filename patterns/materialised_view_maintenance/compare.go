package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 10001
	seedsPerPoint = 2
	updates       = 100

	// The claim: from this many boards per 100 updates the view costs fewer disk operations in total,
	// and at lostRatio it costs more on the smaller tables.
	heldFrom  = 20
	lostRatio = 2
	smallRows = 256
)

// Param names: boards shown per 100 updates, and deliveries on record at the start.
const (
	paramRatio = "boards_per_100_updates"
	paramRows  = "deliveries_at_start"
)

var (
	ratioSweep = []int64{lostRatio, 20, 200}
	rowsSweep  = []int64{64, smallRows, 1024}
)

// Comparison is a board that adds up every delivery against totals kept up to date at each update.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "each board adds up every delivery page",
		With:    "the totals are stored and adjusted at each update",
		Distribution: "No faults. Each case has 100 updates, each a new delivery or, " +
			"with probability 0.1, " +
			"the voiding of a delivery still on record, " +
			"mixed with 2, 20 or 200 board views in a random order, " +
			"on a register that starts with 64, 256 or 1024 deliveries. " +
			"Deliveries are 1 to 50 kilos of one of five materials, drawn evenly. " +
			"Each point has two seeds, which change the deliveries, the order and the voids. " +
			"Eight deliveries share a page and nothing is cached: " +
			"every board and every update reads from the disk.",
		Metrics: []compare.Metric{
			{Name: "disk_ops_per_board", Unit: "operations", Better: "lower"},
			{Name: "disk_ops_per_update", Unit: "operations", Better: "lower"},
			{Name: "total_disk_ops", Unit: "operations", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim(cases),
		Params: []compare.ParamSweep{
			{Name: paramRatio, ClaimMetric: "total_disk_ops"},
			{Name: paramRows, ClaimMetric: "total_disk_ops"},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, ratio := range ratioSweep {
		for _, rows := range rowsSweep {
			for s := 0; s < seedsPerPoint; s++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("r%03d-n%04d-s%d", ratio, rows, s+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramRatio, Value: ratio}, {Name: paramRows, Value: rows},
				}})
			}
		}
	}
	return cases
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	ratio, _ := c.Param(paramRatio)
	rows, _ := c.Param(paramRows)
	w := sim.NewWorld(c.Seed, sim.Options{MaxEvents: maxEvents})
	work := Draw(w.Stream("workload"), int(rows), updates, int(ratio))
	out, err := Run(w.Disk("centre"), w.Log, Config{View: with, Work: work})
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	return compare.Arm{
		Correct:   out.Wrong == 0,
		Acked:     int64(out.Boards + out.Updates),
		Attempted: int64(len(work.Ops)),
		Values:    []int64{out.BoardOps / int64(out.Boards), out.UpdateOps / int64(out.Updates), out.Ops()},
		Events:    w.Processed(),
	}
}

// tally counts, over the cases, where the view cost fewer disk operations in total and where more.
type tally struct {
	heldCases, heldFewer int // cases with at least heldFrom boards per 100 updates: all, and those where the view was cheaper
	lostCases, lostMore  int // cases at lostRatio boards on a table of at most smallRows deliveries: all, and those where the view cost more
}

func count(cases []compare.Case, without, with []compare.Arm) tally {
	var t tally
	for i, c := range cases {
		ratio, _ := c.Param(paramRatio)
		rows, _ := c.Param(paramRows)
		plain, view := without[i].Values[2], with[i].Values[2]
		switch {
		case ratio >= heldFrom:
			t.heldCases++
			if view < plain {
				t.heldFewer++
			}
		case ratio == lostRatio && rows <= smallRows:
			t.lostCases++
			if view > plain {
				t.lostMore++
			}
		}
	}
	return t
}

// claim states the bound: with 20 or more boards per 100 updates the view costs fewer disk operations in total,
// and with 2 on a table of 256 deliveries or fewer it costs more.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		t := count(cases, without, with)
		ok := t.heldCases > 0 && t.heldFewer == t.heldCases && t.lostCases > 0 && t.lostMore == t.lostCases
		return ok, fmt.Sprintf(
			"With the view, total disk operations were lower in %d of %d cases "+
				"with %d or more boards per 100 updates, and higher in %d of %d "+
				"cases with %d boards per 100 updates on a table of %d "+
				"deliveries or fewer.",
			t.heldFewer, t.heldCases, heldFrom, t.lostMore, t.lostCases, lostRatio, smallRows)
	}
}
