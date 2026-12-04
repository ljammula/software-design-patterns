package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "request_routing"

// Traces records the example's two arms, with and without the ownership check, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without an ownership check", false),
		traceArm("with", "with an ownership check and redirect", true),
	}
}

func traceArm(scenario, label string, check bool) patterncli.TraceRun {
	text, w := armRun(label, check)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: firstLine(text),
	}
}

// firstLine is the first line of the arm's block after its label: the reads a non-owner answered.
func firstLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[2])
}
