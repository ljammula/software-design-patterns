package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "rolling_upgrade_compatibility"

// Traces records the example's two arms, the strict and the tolerant readers, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without compatibility (strict readers)", false),
		traceArm("with", "with compatibility (tolerant readers)", true),
	}
}

func traceArm(scenario, label string, tolerant bool) patterncli.TraceRun {
	text, w := armRun(label, tolerant)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: what the fleet processed.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
