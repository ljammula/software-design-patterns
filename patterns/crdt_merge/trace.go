package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "crdt_merge"

// Traces records the example's two arms, without and with a count per point, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a count per point (one number, the larger kept)", exampleConfig(false)),
		traceArm("with", "with a count per point, merged entry by entry", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: reportLine(text),
	}
}

// reportLine is the line that says whether every point reported the total.
func reportLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "every point reports") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
