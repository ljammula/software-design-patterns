package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "monotonic_reads"

// Traces records the example's two arms, without and with the highest version remembered, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without remembering the highest version", exampleConfig(false)),
		traceArm("with", "with the highest version remembered", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastReadLine(text),
	}
}

// lastReadLine is the line that says what the second refresh showed.
func lastReadLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "second refresh showed") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
