package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "hash_vs_range_sharding"

// Traces records the example's two arms, ranges and hashing, with the example's seed. The run passes no
// messages, so a trace holds the stage marks.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without hashing (each desk holds a range of numbers)", false),
		traceArm("with", "with hashing (a hash of the number picks the desk)", true),
	}
}

func traceArm(scenario, label string, hash bool) patterncli.TraceRun {
	text, w := armRun(label, hash)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: busiestLine(text),
	}
}

// busiestLine is the line that says how many check-ins the busiest desk recorded.
func busiestLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "busiest desk") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
