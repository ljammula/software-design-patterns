package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 5001
	seedsPerPoint = 2
	opsPerCase    = 100
	preloadDocs   = 48
	firstNewID    = 1000
)

var (
	shardSweep = []int64{2, 4, 8}
	readSweep  = []int64{10, 50, 90} // lookups per hundred operations
)

// Param names: the shard count, and the lookups out of every hundred operations.
const (
	paramShards = "shards"
	paramReads  = "lookups_per_hundred"
)

// species are the kinds of seed the workload draws from.
var species = []string{"basil", "chard", "dill", "fennel", "kale", "leek", "mint", "okra", "parsley", "sage", "thyme", "yarrow"}

// Correct is the invariant both arms must keep: every operation finished and every lookup returned exactly
// the packets of that species the client had stored by then. want is the number of operations in the run.
func Correct(o Outcome, want int) bool {
	if o.OpsDone != want {
		return false
	}
	for _, a := range o.Answers {
		if !slices.Equal(a.Got, a.Want) {
			return false
		}
	}
	return true
}

// Comparison is the local index against the global index over a sweep of shard count and lookup share.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "local index on each shard",
		With:    "global index split by species",
		Distribution: "No faults. Each case stores 48 packets of 12 species, then runs " +
			"100 operations one after another. " +
			"Each operation is a lookup by species with probability 10, 50 or " +
			"90 in a hundred, " +
			"and otherwise a new packet of a species drawn evenly. " +
			"The shard count is 2, 4 or 8. All nine pairs run " +
			"with two seeds. " +
			"Both arms get the same packets and the same operations. " +
			"A packet goes to the shard its number hashes to; the global " +
			"index puts each species on the shard its name hashes to. " +
			"Messages are counted per kind: a lookup sends one request and one " +
			"reply to each shard it asks; " +
			"a new packet sends one request and one acknowledgement, and with a " +
			"global index a second request and " +
			"acknowledgement when the species' index shard is not the packet's own shard. " +
			"The global arm is not cheaper everywhere: at a low lookup share " +
			"its writes cost more than it saves on lookups.",
		Metrics: []compare.Metric{
			{Name: "lookup_messages", Unit: "messages", Better: "lower"},
			{Name: "write_messages", Unit: "messages", Better: "lower"},
			{Name: "total_messages", Unit: "messages", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim,
		Params: []compare.ParamSweep{
			{Name: paramShards},
			{Name: paramReads, ClaimMetric: "total_messages"},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, s := range shardSweep {
		for _, r := range readSweep {
			for i := 0; i < seedsPerPoint; i++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("s%d-r%02d-%d", s, r, i+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramShards, Value: s}, {Name: paramReads, Value: r},
				}})
			}
		}
	}
	return cases
}

// workload draws the packets on file and the operations of one case from the seed's workload stream, so both
// arms of a case see the same ones.
func workload(seed uint64, readsPerHundred int64) ([]Doc, []Op) {
	r := sim.NewWorld(seed, sim.Options{}).Stream("workload")
	var docs []Doc
	for i := 0; i < preloadDocs; i++ {
		docs = append(docs, Doc{ID: int64(i + 1), Species: species[r.Pick(len(species))]})
	}
	var ops []Op
	next := int64(firstNewID)
	for i := 0; i < opsPerCase; i++ {
		if r.Below(100) < readsPerHundred {
			ops = append(ops, Op{Query: species[r.Pick(len(species))]})
			continue
		}
		ops = append(ops, Op{Write: true, Doc: Doc{ID: next, Species: species[r.Pick(len(species))]}})
		next++
	}
	return docs, ops
}

func configFor(c compare.Case, with bool) Config {
	shards, _ := c.Param(paramShards)
	reads, _ := c.Param(paramReads)
	docs, ops := workload(c.Seed, reads)
	return Config{Global: with, Shards: int(shards), Preload: docs, Ops: ops}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := configFor(c, with)
	out, w := Scenario(c.Seed, cfg, maxEvents)
	arm := compare.Arm{
		Correct:   Correct(*out, len(cfg.Ops)),
		Acked:     int64(out.OpsDone),
		Attempted: int64(len(cfg.Ops)),
		Values:    []int64{out.QueryMessages, out.WriteMessages, out.QueryMessages + out.WriteMessages},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// tally is what the claim counts over the sweep.
type tally struct {
	cases, correct       int // cases where both arms answered every lookup in full
	lookupsCheaper       int // cases where the global arm sent fewer lookup messages
	lookupCases          int // cases with at least one lookup
	writesCheaper        int // cases where the local arm sent fewer messages for new packets
	writeCases           int // cases with at least one new packet
	globalCheaperOverall int // cases where the global arm sent fewer messages in all
	localCheaperOverall  int // cases where the local arm sent fewer messages in all
}

func count(without, with []compare.Arm) tally {
	var t tally
	for i := range without {
		t.cases++
		if without[i].Correct && with[i].Correct {
			t.correct++
		}
		if without[i].Values[0] > 0 {
			t.lookupCases++
			if with[i].Values[0] < without[i].Values[0] {
				t.lookupsCheaper++
			}
		}
		if without[i].Values[1] > 0 {
			t.writeCases++
			if without[i].Values[1] < with[i].Values[1] {
				t.writesCheaper++
			}
		}
		switch {
		case with[i].Values[2] < without[i].Values[2]:
			t.globalCheaperOverall++
		case without[i].Values[2] < with[i].Values[2]:
			t.localCheaperOverall++
		}
	}
	return t
}

// claim states the trade: in every case the global index sends fewer messages for lookups and the local index
// fewer for new packets, and both arms return the right packets. The totals show which side wins overall.
func claim(without, with []compare.Arm) (bool, string) {
	t := count(without, with)
	ok := t.cases > 0 && t.correct == t.cases &&
		t.lookupsCheaper == t.lookupCases && t.writesCheaper == t.writeCases
	return ok, "Both arms returned every packet in " + strconv.Itoa(t.correct) + " of " + strconv.Itoa(t.cases) + " cases. " +
		"The global index sent fewer lookup messages in " + strconv.Itoa(t.lookupsCheaper) + " of " + strconv.Itoa(t.lookupCases) + " cases, " +
		"and the local index fewer messages for new packets in " + strconv.Itoa(t.writesCheaper) + " of " + strconv.Itoa(t.writeCases) + ". " +
		"Over a whole case the global index sent fewer messages in " + strconv.Itoa(t.globalCheaperOverall) +
		" cases and the local index in " + strconv.Itoa(t.localCheaperOverall) + "."
}
