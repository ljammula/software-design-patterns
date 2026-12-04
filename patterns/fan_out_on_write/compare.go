package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed   = 13001
	seedsPerRow = 4
	subscribers = 200
	channels    = 10
	noticeCount = 30
	noticeGapMs = 200
	firstAtMs   = 20
	readAfterMs = 30 // reads start this long after their notice, once its copies have landed
	runUntilMs  = firstAtMs + noticeCount*noticeGapMs + 500
)

// Param names: how many of the 200 residents follow channel 0, and inbox views per notice.
const (
	paramBig   = "subscribers_of_channel_0"
	paramReads = "reads_per_notice"
)

var (
	bigSweep   = []int64{10, 50, 200}
	readsSweep = []int64{1, 10, 100}
)

// drawWorkload builds the notices and the reads from the seed's own workload stream. Notice i goes to channel
// (i + offset) mod 10, so every channel gets three notices, and each notice is followed by readsEach inbox views
// of residents drawn evenly from the 200.
func drawWorkload(seed uint64, readsEach int) ([]Notice, []ReadAt) {
	r := sim.NewWorld(seed, sim.Options{}).Stream("workload")
	offset := int(r.Below(channels))
	var notices []Notice
	var reads []ReadAt
	for i := 0; i < noticeCount; i++ {
		at := int64(firstAtMs + i*noticeGapMs)
		notices = append(notices, Notice{At: at, Channel: (i + offset) % channels})
		for k := 0; k < readsEach; k++ {
			reads = append(reads, ReadAt{At: at + readAfterMs + int64(k), Subscriber: int(r.Below(subscribers))})
		}
	}
	return notices, reads
}

// Comparison is asking each followed channel when an inbox opens against copying each notice into every
// follower's inbox, over a sweep of follower counts and read rates.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "when an inbox opens, ask each channel its owner subscribes to",
		With:    "copy each notice into every subscriber's inbox when it is posted",
		Distribution: "No faults. 200 residents each subscribe to 3 of 10 alert channels. " +
			"30 notices are posted, one every 200 ms, three to each channel " +
			"in an order shifted by a random amount. " +
			"Channel 0 has 10, 50 or all 200 residents subscribed to it, " +
			"and the other residents are shared evenly among the nine other channels. " +
			"After each notice, 1, 10 or 100 residents drawn evenly from the 200 " +
			"open their inbox, one every ms starting 30 ms later. " +
			"An inbox shows the 5 newest notices of the channels its owner subscribes to, " +
			"and both arms must show the same five. " +
			"Each message takes 1 to 10 ms. " +
			"All nine pairs run with four seeds; the store operations counted are " +
			"lookups of a channel or an inbox and appends to one.",
		Metrics: []compare.Metric{
			{Name: "lookups_per_view", Unit: "lookups", Better: "lower"},
			{Name: "writes_per_notice", Unit: "writes", Better: "lower"},
			{Name: "store_operations", Unit: "operations", Better: "lower"},
			{Name: "largest_burst", Unit: "writes", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim(cases),
		Params: []compare.ParamSweep{
			{Name: paramBig, ClaimMetric: "largest_burst"},
			{Name: paramReads, ClaimMetric: "store_operations"},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, big := range bigSweep {
		for _, reads := range readsSweep {
			for i := 0; i < seedsPerRow; i++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("b%03d-r%03d-%d", big, reads, i+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramBig, Value: big}, {Name: paramReads, Value: reads},
				}})
			}
		}
	}
	return cases
}

func configFor(c compare.Case, push bool) Config {
	big, _ := c.Param(paramBig)
	reads, _ := c.Param(paramReads)
	notices, views := drawWorkload(c.Seed, int(reads))
	return Config{Push: push, Subscribers: subscribers, Channels: channels, Big: int(big), Notices: notices, Reads: views}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := configFor(c, with)
	out, w := Scenario(c.Seed, cfg, runUntilMs, maxEvents)
	arm := compare.Arm{
		Correct:   out.Reads == len(cfg.Reads) && out.CorrectReads == len(cfg.Reads),
		Acked:     int64(out.CorrectReads),
		Attempted: int64(len(cfg.Reads)),
		Values: []int64{
			out.Lookups / int64(max(out.Reads, 1)), out.Writes / int64(max(out.Notices, 1)), out.Lookups + out.Writes, out.LargestBurst,
		},
		Events: w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}

// copiesWritten is the inbox copies the notices of a case cause with fan-out on write: one per follower.
func copiesWritten(cfg Config) int64 {
	followed := followers(cfg)
	total := int64(0)
	for _, n := range cfg.Notices {
		total += int64(len(followed[n.Channel]))
	}
	return total
}

// pushPays is the break-even rule, worked out from the case alone. Asking each channel costs followsEach lookups
// a view and copying costs one, so copying saves (followsEach-1) lookups per view; it pays when that saving over
// all the views is more than the inbox copies written.
func pushPays(cfg Config) bool {
	return copiesWritten(cfg) < int64(followsEach-1)*int64(len(cfg.Reads))
}

// tally is what the claim counts over the sweep.
type tally struct {
	cases                     int
	oneLookup                 int // cases with 1 lookup per view with copies and followsEach without
	rule, pushFewer, agree    int // the rule says copying pays; it used fewer operations; the two agree
	burstUp                   int // cases where one notice caused more writes with copying than without
	lowestBurst, highestBurst int64
}

func count(cases []compare.Case, without, with []compare.Arm) tally {
	var t tally
	for i, c := range cases {
		t.cases++
		if with[i].Values[0] == 1 && without[i].Values[0] == followsEach {
			t.oneLookup++
		}
		says, did := pushPays(configFor(c, true)), with[i].Values[2] < without[i].Values[2]
		if says {
			t.rule++
		}
		if did {
			t.pushFewer++
		}
		if says == did {
			t.agree++
		}
		if with[i].Values[3] > without[i].Values[3] {
			t.burstUp++
		}
		t.highestBurst = max(t.highestBurst, with[i].Values[3])
	}
	return t
}

// claim states what holds. Copying cuts an inbox view from 3 lookups to 1 in every case. It uses fewer store
// operations in exactly the cases where the inbox copies written are fewer than twice the views (the break-even
// rule), and in every case one notice can cause far more writes than without it.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		if len(without) != len(cases) || len(with) != len(cases) {
			return false, "the arms do not line up with the cases"
		}
		t := count(cases, without, with)
		ok := t.cases == len(cases) && t.oneLookup == t.cases && t.agree == t.cases && t.burstUp == t.cases
		return ok, fmt.Sprintf(
			"Copying cut an inbox view from %d lookups to 1 in %d of %d cases. "+
				"It used fewer store operations in %d cases. "+
				"The break-even rule, copies written below %d times the views, "+
				"picks %d cases and matched the result in %d of %d. "+
				"Per channel, the hybrid point is the same rule: copy only to a channel "+
				"with fewer subscribers than %d times the views per notice. "+
				"In every case one notice could cause more writes with copying: "+
				"up to %d, against 1 without it.",
			followsEach, t.oneLookup, t.cases, t.pushFewer, followsEach-1, t.rule, t.agree, t.cases,
			followsEach-1, t.highestBurst)
	}
}
