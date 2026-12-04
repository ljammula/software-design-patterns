package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "schema_evolution"

// Traces records the example's two arms, the positional run and the tagged run, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without field tags (fields stored by position)", false),
		traceArm("with", "with field tags (tag, length and value; unknown fields kept)", true),
	}
}

func traceArm(scenario, label string, arg bool) patterncli.TraceRun {
	text, w := armRun(label, arg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: the last problem line, or the cards a release could not decode.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
