package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 2001
	seedsPerPoint = 4
	minVNodesHeld = 16 // the claim covers rings with at least this many points per server
)

var (
	nodeSweep  = []int64{4, 16, 64}
	vnodeSweep = []int64{1, 16, 128}
)

// Param names: servers before the join, and ring points per server.
const (
	paramNodes  = "servers"
	paramVNodes = "points_per_server"
)

// Comparison is the hash ring against hash mod N, over a sweep of cluster sizes and points per server.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "hash mod N",
		With:    "hash ring",
		Distribution: "No faults. Each case places 10000 keys on N servers, " +
			"adds one server, and places the keys again. " +
			"N is 4, 16 or 64 and the ring has " +
			"1, 16 or 128 points per server; " +
			"each of the nine pairs runs with four seeds, " +
			"which change every key and server name. " +
			"The mod N arm does not use the points setting.",
		Metrics: []compare.Metric{
			{Name: "keys_moved", Unit: "keys", Better: "lower"},
			{Name: "busiest_server_per_thousand_of_even_share", Unit: "per thousand", Better: "lower"},
		},
		Cases: cases,
		Run:   runCase,
		Claim: claim(cases),
		Params: []compare.ParamSweep{
			{Name: paramNodes, ClaimMetric: "keys_moved"},
			{Name: paramVNodes, ClaimMetric: "busiest_server_per_thousand_of_even_share"},
		},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, n := range nodeSweep {
		for _, v := range vnodeSweep {
			for s := 0; s < seedsPerPoint; s++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("n%02d-v%03d-s%d", n, v, s+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramNodes, Value: n}, {Name: paramVNodes, Value: v},
				}})
			}
		}
	}
	return cases
}

func configFor(c compare.Case, with bool) Config {
	nodes, _ := c.Param(paramNodes)
	vnodes, _ := c.Param(paramVNodes)
	return Config{Seed: c.Seed, Nodes: int(nodes), Keys: KeyCount, Ring: with, VNodes: int(vnodes)}
}

func runCase(c compare.Case, with bool) compare.Arm {
	w := sim.NewWorld(c.Seed, sim.Options{})
	out, err := Run(w.Log, configFor(c, with))
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	return compare.Arm{
		Correct:   true,
		Acked:     KeyCount,
		Attempted: KeyCount,
		Values:    []int64{int64(out.Moved), int64(out.MaxLoadPerThousand)},
		Events:    w.Processed(),
	}
}

// tally is what the claim counts over the sweep.
type tally struct {
	ringCases, ringWithin   int // rings with at least minVNodesHeld points: cases, and cases within 2K/(N+1)
	modCases, modAtLeast    int // every case: mod N moved at least K/2
	thinCases, thinOver     int // rings with one point: cases, and cases over 2K/(N+1)
	worstThin, worstThick   int64
	worstMod                int64
	thinWorseThanModBalance int
}

func count(cases []compare.Case, without, with []compare.Arm) tally {
	var t tally
	for i, c := range cases {
		n, _ := c.Param(paramNodes)
		v, _ := c.Param(paramVNodes)
		bound := int64(2*KeyCount) / (n + 1)
		movedWith, movedWithout := with[i].Values[0], without[i].Values[0]
		loadWith, loadWithout := with[i].Values[1], without[i].Values[1]
		t.modCases++
		if movedWithout >= KeyCount/2 {
			t.modAtLeast++
		}
		t.worstMod = max(t.worstMod, loadWithout)
		switch {
		case v >= minVNodesHeld:
			t.ringCases++
			if movedWith <= bound {
				t.ringWithin++
			}
			t.worstThick = max(t.worstThick, loadWith)
		case v == 1:
			t.thinCases++
			if movedWith > bound {
				t.thinOver++
			}
			t.worstThin = max(t.worstThin, loadWith)
			if loadWith > loadWithout {
				t.thinWorseThanModBalance++
			}
		}
	}
	return t
}

// claim states the bound: with 16 or more points per server the ring moves at most 2K/(N+1) keys,
// and hash mod N moves at least K/2, in every case. It also reports where the ring loses.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		t := count(cases, without, with)
		ok := t.ringCases > 0 && t.ringWithin == t.ringCases && t.modAtLeast == t.modCases
		return ok, fmt.Sprintf(
			"With 16 or more points per server the ring moved at most 2K/(N+1) keys "+
				"in %d of %d cases, "+
				"and hash mod N moved at least K/2 keys "+
				"in %d of %d cases (K = %d). "+
				"With one point per server (%d cases) "+
				"the ring moved more than 2K/(N+1) keys in %d, "+
				"and its busiest server held more than mod N's in %d; "+
				"that server held up to %d per thousand of an even share with one point, "+
				"%d with 16 or more points, and %d under mod N.",
			t.ringWithin, t.ringCases, t.modAtLeast, t.modCases, KeyCount,
			t.thinCases, t.thinOver, t.thinWorseThanModBalance,
			t.worstThin, t.worstThick, t.worstMod)
	}
}
