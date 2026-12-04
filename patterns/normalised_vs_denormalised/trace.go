package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "normalised_vs_denormalised"

// Traces records the example's two arms, the singer-number run and the copied-name run, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a copy (each entry holds a singer number)", false),
		traceArm("with", "with the name copied into each entry", true),
	}
}

func traceArm(scenario, label string, arg bool) patterncli.TraceRun {
	text, w := armRun(label, arg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: how many names were shown wrong.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
