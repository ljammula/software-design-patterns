package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "shuffle_sort_merge_join"

// Traces records the example's two arms, the single nested-loop worker and the shuffle with sort-merge,
// with the example's seed. The records are too many to trace, so the trace keeps marks and each worker's result.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a shuffle", exampleConfig(false)),
		traceArm("with", "with a shuffle and sort-merge", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: comparisonsLine(text),
	}
}

// comparisonsLine is the line that says how many comparisons the arm made.
func comparisonsLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "key comparisons") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
