package main

import (
	"fmt"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	firstSeed     = 11001
	seedsPerPoint = 2
	nodeCount     = 3000
	runUntilMs    = 1 << 30

	// the claim: from this depth, the traversal query answers faster in every case
	claimDepth = 3
)

// Param names: how many references deep the question goes, and how many references each node holds.
const (
	paramDepth = "depth"
	paramFan   = "references_per_node"
)

var (
	depthSweep = []int64{1, 3, 5}
	fanSweep   = []int64{2, 4, 8}
)

// Comparison is a traversal query run by the server against one lookup for each course from the client,
// over three depths and three fan-outs.
func (pattern) Comparison() compare.Spec {
	cases := drawCases()
	return compare.Spec{
		Kind:    compare.KindCost,
		Without: "the client looks up one course at a time and follows the references itself",
		With:    "one traversal query, walked by the server next to its disk",
		Distribution: "No faults. Each case has 3000 courses. Course i lists 2, 4 or 8 distinct " +
			"courses drawn uniformly from the courses numbered below i " +
			"(all of them when there are fewer). " +
			"The question starts at course 2999 and asks for every course within " +
			"1, 3 or 5 steps. " +
			"Each message takes 1 to 10 ms, so a round trip takes " +
			"2 to 20 ms. " +
			"The server spends 1 ms reading one course's list and does one " +
			"request at a time. " +
			"Without the query the client asks for one list at a time, " +
			"in the order it learns of the courses, " +
			"which is the cost of following references by lookups, " +
			"and it needs no list for the courses at the last step. " +
			"A client that asks for a whole level of courses in one request " +
			"is not modelled: it would need one round trip for each level, " +
			"between the two arms shown. " +
			"Both arms read the same lists. Every combination runs with two seeds.",
		Metrics: []compare.Metric{
			{Name: "round_trips", Unit: "requests", Better: "lower"},
			{Name: "virtual_ms_to_answer", Unit: "ms", Better: "lower"},
			{Name: "server_lists_read", Unit: "lists", Better: "lower"},
			{Name: "longest_server_request_ms", Unit: "ms", Better: "lower"},
		},
		Cases:  cases,
		Run:    runCase,
		Claim:  claim(cases),
		Params: []compare.ParamSweep{{Name: paramDepth}, {Name: paramFan}},
	}
}

func drawCases() []compare.Case {
	var cases []compare.Case
	for _, d := range depthSweep {
		for _, f := range fanSweep {
			for s := 0; s < seedsPerPoint; s++ {
				seed := uint64(firstSeed + len(cases))
				id := fmt.Sprintf("d%d-f%d-s%d", d, f, s+1)
				cases = append(cases, compare.Case{ID: id, Seed: seed, Params: []compare.Param{
					{Name: paramDepth, Value: d}, {Name: paramFan, Value: f},
				}})
			}
		}
	}
	return cases
}

func runCase(c compare.Case, with bool) compare.Arm {
	depth, _ := c.Param(paramDepth)
	fan, _ := c.Param(paramFan)
	if fan < 1 {
		return compare.Arm{Err: "graph_traversal: a case needs at least one reference per node"}
	}
	w := sim.NewWorld(c.Seed, sim.Options{})
	g := Draw(w.Stream("workload"), nodeCount, int(fan))
	out, err := Run(w, w, w.Log, w.Disk("server"), Config{Traversal: with, Graph: g, Start: nodeCount - 1, Depth: int(depth)})
	if err != nil {
		return compare.Arm{Err: err.Error()}
	}
	w.Run(runUntilMs)
	if w.Overflow() {
		return compare.Arm{Err: "event cap reached"}
	}
	if out.Err != nil {
		return compare.Arm{Err: out.Err.Error()}
	}
	return compare.Arm{
		Correct:   out.Done && out.Wrong == 0,
		Acked:     int64(len(out.Result)),
		Attempted: int64(len(Reach(g, nodeCount-1, int(depth)))),
		Values:    []int64{int64(out.RoundTrips), out.DoneAt, int64(out.ServerReads), out.LongestMs},
		Events:    w.Processed(),
	}
}

// claim states the bound: the traversal query took exactly one round trip in every case, the server read
// as many lists in both arms, and from claimDepth steps on the answer came sooner in every case. The longest
// request is reported, not claimed.
func claim(cases []compare.Case) func(without, with []compare.Arm) (bool, string) {
	return func(without, with []compare.Arm) (bool, string) {
		once, same, deep, faster := 0, 0, 0, 0
		for i := range with {
			if with[i].Values[0] == 1 {
				once++
			}
			if with[i].Values[2] == without[i].Values[2] {
				same++
			}
			if depth, _ := cases[i].Param(paramDepth); depth >= claimDepth {
				deep++
				if with[i].Values[1] < without[i].Values[1] {
					faster++
				}
			}
		}
		ok := len(with) > 0 && len(with) == len(cases) && len(without) == len(with) &&
			once == len(with) && same == len(with) && deep > 0 && faster == deep
		return ok, fmt.Sprintf(
			"The traversal query took one round trip in %d of %d cases, "+
				"and the server read as many lists in both arms in %d of %d. "+
				"From %d steps deep it had the answer sooner in %d of %d cases. "+
				"Its longest request on the server is reported and is not claimed to be short.",
			once, len(with), same, len(with), claimDepth, faster, deep)
	}
}
