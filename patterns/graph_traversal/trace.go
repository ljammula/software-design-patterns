package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "graph_traversal"

// Traces records the example's two arms, the one-at-a-time client and the traversal query, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", armLabel(false), false),
		traceArm("with", armLabel(true), true),
	}
}

func traceArm(scenario, label string, traversal bool) patterncli.TraceRun {
	text, w := armRun(label, traversal)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: how many answers differed from the true set.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
