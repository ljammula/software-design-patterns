package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "linearizable_register"

// Traces records the example's two arms, without and with write-back, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without write-back (a read returns the newest of two replies)", false),
		traceArm("with", "with write-back (a read stores what it found on two posts first)", true),
	}
}

func traceArm(scenario, label string, writeBack bool) patterncli.TraceRun {
	text, w := armRun(label, writeBack)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: whether the history fits one order.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
