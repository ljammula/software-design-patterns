package main

import (
	"fmt"
	"slices"

	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 3001
	seedsPerPoint = 4
	totalCalls    = 12000 // lookups per case, whatever k is, so the arms' call counts share a base
	extraCallCap  = 100   // per thousand lookups
	hedgeHeldK    = 5     // the p99 claim covers fan-outs of at least this many lookups
	hedgeHeldHits = 50    // ... where k x stall share, per thousand, is at least this: 5 pages in 100 meet a stall
	hedgeHeldBoth = 10000 // ... and k x stall share squared, per million, is at most this: under 1 page in 100 meets two
)

var (
	kSweep    = []int64{1, 5, 20}
	slowSweep = []int64{1, 10, 50}
)

// Param names: lookups per page, and stalling lookups per thousand.
const (
	paramK    = "lookups_per_page"
	paramSlow = "stalls_per_thousand"
)

// Comparison is hedged requests against waiting for every first copy, over a sweep of fan-out and stall share.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "ask each lookup once and wait for every answer",
		With:    "send a second copy after the usual p95; the first reply wins",
		Distribution: "No faults. Each case builds pages from 12000 lookups in all: " +
			"12000 pages of one lookup, 2400 of five or 600 " +
			"of twenty, one page every 10 ms. " +
			"Each copy of a lookup lands on a stalling server " +
			"with probability 1, 10 or 50 per thousand, and a " +
			"stalled server needs 300 to 400 ms " +
			"where a healthy one needs 10 to 20 ms. " +
			"The network adds 1 to 10 ms each way, and " +
			"the two servers run any number of lookups at once. " +
			"" +
			"All nine pairs of fan-out and stall share run with four seeds. " +
			"Both arms meet the same stalls: the work of a " +
			"copy depends only on the seed and the lookup.  " +
			"The network delay of each message comes from a hash " +
			"of the seed, the lookup, the copy and the direction, " +
			"" +
			"so both arms see the same delays and the same stalls. " +
			"The p99 claim is about the cases with 5 or " +
			"more lookups per page; the rule that picks " +
			"which of them it holds for was chosen from this sweep: " +
			"at least 5 pages in 100 meet a stall and " +
			"fewer than 1 in 100 meet a stall on both " +
			"copies. " +
			"The second copy goes to the other server after 35 ms, " +
			"the 95th percentile of a healthy lookup.",
		Metrics: []compare.Metric{
			{Name: "p50_ms", Unit: "ms", Better: "lower"},
			{Name: "p99_ms", Unit: "ms", Better: "lower"},
			{Name: "backend_calls", Unit: "calls", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim(cases),
		Params: []compare.ParamSweep{
			{Name: paramK},
			{Name: paramSlow, ClaimMetric: "backend_calls"},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, k := range kSweep {
		for _, s := range slowSweep {
			for i := 0; i < seedsPerPoint; i++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("k%02d-s%02d-%d", k, s, i+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramK, Value: k}, {Name: paramSlow, Value: s},
				}})
			}
		}
	}
	return cases
}

func configFor(c compare.Case, with bool) Config {
	k, _ := c.Param(paramK)
	slow, _ := c.Param(paramSlow)
	return Config{Seed: c.Seed, K: int(k), Requests: totalCalls / int(k), SlowPerThousand: slow, Hedge: with}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := configFor(c, with)
	out, w := scenarioCapped(cfg, maxEvents)
	arm := compare.Arm{
		Correct:   len(out.LatenciesMs) == cfg.Requests,
		Acked:     int64(len(out.LatenciesMs)),
		Attempted: int64(cfg.Requests),
		Values:    []int64{percentile(out.LatenciesMs, 50), percentile(out.LatenciesMs, 99), out.Calls},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// percentile is the nearest-rank percentile of the values; 0 for none.
func percentile(values []int64, pct int) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	rank := (len(sorted)*pct + 99) / 100
	return sorted[max(rank, 1)-1]
}

// tally is what the claim counts over the sweep.
type tally struct {
	held, heldHalved       int   // cases the p99 claim covers, and those where p99 at least halved
	cases, withinExtra     int   // every case: with arm's extra calls within the cap
	worstExtra             int64 // largest extra calls per thousand lookups
	wide, wideHalved       int   // every case with k >= hedgeHeldK, and those where p99 at least halved
	other, otherHalved     int   // cases the rule does not cover, and those where p99 at least halved
	worstUncoveredP99Ratio int64 // largest with/without p99 among uncovered cases, per thousand
}

// covered says whether the p99 claim applies: stalls are common enough to set the p99 without hedging
// (5 pages in 100 meet one), and a lookup stalling on both copies is rare enough to stay under it
// (under 1 page in 100).
func covered(k, slow int64) bool {
	return k >= hedgeHeldK && k*slow >= hedgeHeldHits && k*slow*slow <= hedgeHeldBoth
}

func count(cases []compare.Case, without, with []compare.Arm) tally {
	var t tally
	for i, c := range cases {
		k, _ := c.Param(paramK)
		slow, _ := c.Param(paramSlow)
		p99Without, p99With := without[i].Values[1], with[i].Values[1]
		halved := p99With*2 <= p99Without
		extra := (with[i].Values[2] - without[i].Values[2]) * 1000 / without[i].Values[2]
		t.cases++
		t.worstExtra = max(t.worstExtra, extra)
		if extra <= extraCallCap {
			t.withinExtra++
		}
		if k >= hedgeHeldK {
			t.wide++
			if halved {
				t.wideHalved++
			}
		}
		if covered(k, slow) {
			t.held++
			if halved {
				t.heldHalved++
			}
			continue
		}
		t.other++
		if halved {
			t.otherHalved++
		}
		t.worstUncoveredP99Ratio = max(t.worstUncoveredP99Ratio, p99With*1000/max(p99Without, 1))
	}
	return t
}

// claim states what holds. Over every case with 5 or more lookups per page it counts those where p99 with hedging
// is at most half of p99 without. The rule that picks the cases where it holds (at least 5 pages in 100 meet a
// stall and fewer than 1 in 100 meet two) was chosen from this sweep, and the claim is that p99 is halved in all
// of them, with every case's extra calls within 100 per thousand lookups.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		t := count(cases, without, with)
		ok := t.held > 0 && t.heldHalved == t.held && t.withinExtra == t.cases
		return ok, fmt.Sprintf(
			"Over the %d cases with 5 or more lookups per "+
				"page, p99 with hedging was at most half of p99 "+
				"without in %d. "+
				"Where at least 5 pages in 100 meet a stall "+
				"and fewer than 1 in 100 meet a stall on "+
				"both copies "+
				"(a rule chosen from this sweep), it was halved in %d of %d cases. "+
				"The second copies stayed within %d extra calls per thousand "+
				"lookups in %d of %d cases "+
				"(worst: %d per thousand). "+
				"In the other %d cases p99 was halved in %d, "+
				"and the with arm's p99 reached %d per thousand of the without arm's.",
			t.wide, t.wideHalved, t.heldHalved, t.held, extraCallCap, t.withinExtra, t.cases, t.worstExtra,
			t.other, t.otherHalved, t.worstUncoveredP99Ratio)
	}
}
