package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "event_sourcing"

// Traces records the example's two arms, the in-place store and the event log, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without an event log (level updated in place)", false),
		traceArm("with", "with an event log (every move kept, level rebuilt by replay)", true),
	}
}

func traceArm(scenario, label string, keep bool) patterncli.TraceRun {
	text, w := armRun(label, keep)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: what the reader saw.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
