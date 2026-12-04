package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "total_order_log"

// Traces records the example's two arms, without and with a sequencer, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a sequencer (each window applies changes as they arrive)", false),
		traceArm("with", "with a sequencer (one numbered order, applied in number order)", true),
	}
}

func traceArm(scenario, label string, sequenced bool) patterncli.TraceRun {
	text, w := armRun(label, sequenced)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: whether the windows agree.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
