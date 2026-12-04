package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed   = 11001
	seedsPerRow = 4
	collections = 48
	initial     = 4
	scaleAtMs   = 20
	readCount   = 300
	readGapMs   = 2
	runUntilMs  = 5000

	readyBoundMs     = 20 // the claim: added machines are ready within this long of being added
	readPriceBoundMs = 45 // the claim: shared storage adds at most this to the mean read
)

// Param names: machines added, and scans per thousand reads.
const (
	paramAdded = "machines_added"
	paramScan  = "scans_per_thousand"
)

var (
	addedSweep = []int64{1, 4, 12}
	scanSweep  = []int64{0, 100, 500}
)

// drawReads draws n reads, one every gapMs from startMs, from the seed's own workload stream: the collection
// each needs and whether it scans it. The same seed gives the same reads to both arms.
func drawReads(seed uint64, n int, startMs, gapMs, scanPerThousand int64, collections int) []Read {
	r := sim.NewWorld(seed, sim.Options{}).Stream("workload")
	reads := make([]Read, n)
	for i := range reads {
		reads[i] = Read{
			At:         startMs + int64(i+1)*gapMs,
			Collection: int(r.Below(int64(collections))),
			Scan:       r.PerThousand(scanPerThousand),
		}
	}
	return reads
}

// Comparison is a cluster of machines with their own disks against one with a shared store, over a sweep of
// machines added and of scans in the read mix.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "each collection lives on one machine's own disk",
		With:    "every collection lives in a shared store; machines fetch from it",
		Distribution: "No faults. The archive holds 48 collections of 100 MB on 4 machines. " +
			"At 20 ms, 1, 4 or 12 machines are added. " +
			"Then 300 reads arrive, one every 2 ms, each for a collection " +
			"drawn evenly from the 48. " +
			"A read is a scan of the whole collection with probability 0, 0.1 or 0.5, " +
			"and otherwise a lookup of one small record. " +
			"A machine's disk moves 4 MB per ms and the network 2 MB per ms; " +
			"an added machine takes 10 ms to start. " +
			"Without shared storage a collection moves from the busiest machine " +
			"to an added one, one at a time per sending machine, " +
			"and reads go to the machine that holds the collection at that moment. " +
			"With shared storage reads go to the running machines in turn. " +
			"Each message takes 1 to 10 ms. All nine pairs run with four seeds; " +
			"both arms of a case see the same reads.",
		Metrics: []compare.Metric{
			{Name: "bytes_moved_mb", Unit: "MB", Better: "lower"},
			{Name: "mean_read_ms", Unit: "ms", Better: "lower"},
			{Name: "ms_until_added_ready", Unit: "ms", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim(cases),
		Params: []compare.ParamSweep{
			{Name: paramAdded, ClaimMetric: "bytes_moved_mb"},
			{Name: paramScan, ClaimMetric: "mean_read_ms"},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, added := range addedSweep {
		for _, scan := range scanSweep {
			for i := 0; i < seedsPerRow; i++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("a%02d-s%03d-%d", added, scan, i+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramAdded, Value: added}, {Name: paramScan, Value: scan},
				}})
			}
		}
	}
	return cases
}

func configFor(c compare.Case, shared bool) Config {
	added, _ := c.Param(paramAdded)
	scan, _ := c.Param(paramScan)
	return Config{
		Shared: shared, Initial: initial, Added: int(added), Collections: collections, ScaleAtMs: scaleAtMs,
		Reads: drawReads(c.Seed, readCount, scaleAtMs, readGapMs, scan, collections),
	}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := configFor(c, with)
	out, w := Scenario(c.Seed, cfg, runUntilMs, maxEvents)
	arm := compare.Arm{
		Correct:   out.Answered == len(cfg.Reads),
		Acked:     int64(out.Answered),
		Attempted: int64(len(cfg.Reads)),
		Values:    []int64{out.BytesMovedMB, out.TotalReadMs / int64(max(out.Answered, 1)), out.ReadyMs},
		Absent:    []bool{false, out.Answered == 0, out.ReadyMs < 0},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// tally is what the claim counts over the sweep.
type tally struct {
	cases                   int
	noBytes, withoutMoved   int   // with arm moved nothing; without arm moved something
	ready                   int   // cases where the added machines were ready within the bound with shared storage
	slowestWithReady        int64 // slowest time to ready with shared storage
	fastestWithoutReady     int64 // fastest time to ready without it
	slowerWithout           int   // cases where the own-disk machines took longer to be ready
	priced                  int   // cases where the mean read rose by at most the bound
	lowestRise, highestRise int64 // mean read with shared storage minus without, over the cases
}

func count(without, with []compare.Arm) tally {
	t := tally{lowestRise: 1 << 40, fastestWithoutReady: 1 << 40}
	for i := range with {
		t.cases++
		if with[i].Values[0] == 0 {
			t.noBytes++
		}
		if without[i].Values[0] > 0 {
			t.withoutMoved++
		}
		readyWith, readyWithout := with[i].Values[2], without[i].Values[2]
		t.slowestWithReady = max(t.slowestWithReady, readyWith)
		t.fastestWithoutReady = min(t.fastestWithoutReady, readyWithout)
		if readyWith <= readyBoundMs {
			t.ready++
		}
		if readyWithout > readyWith {
			t.slowerWithout++
		}
		rise := with[i].Values[1] - without[i].Values[1]
		t.lowestRise, t.highestRise = min(t.lowestRise, rise), max(t.highestRise, rise)
		if rise <= readPriceBoundMs {
			t.priced++
		}
	}
	return t
}

// claim states what holds. With shared storage no bytes move when machines are added and the added machines are
// ready within 20 ms, where machines with their own disks move data and take longer in every case; the price is a
// slower mean read, by at most 45 ms.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		t := count(without, with)
		ok := t.cases == len(cases) && t.noBytes == t.cases && t.withoutMoved == t.cases &&
			t.ready == t.cases && t.slowerWithout == t.cases && t.priced == t.cases
		return ok, fmt.Sprintf(
			"With shared storage no data moved when "+
				"machines were added in %d of %d cases, "+
				"while machines with their own disks moved data in %d. "+
				"The added machines were ready within %d ms in %d cases (slowest: %d ms); "+
				"with own disks they took longer in %d cases (fastest: %d ms). "+
				"The price is a slower read: the mean read with shared storage was "+
				"%d to %d ms above the mean read with own disks, "+
				"within %d ms in %d cases.",
			t.noBytes, t.cases, t.withoutMoved, readyBoundMs, t.ready, t.slowestWithReady,
			t.slowerWithout, t.fastestWithoutReady, t.lowestRise, t.highestRise, readPriceBoundMs, t.priced)
	}
}
