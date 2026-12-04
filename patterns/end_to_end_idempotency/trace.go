package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "end_to_end_idempotency"

// Traces records the example's two arms, without and with a stored request id, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a request id", exampleConfig(false)),
		traceArm("with", "with the request id stored in the same write", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: totalLine(text),
	}
}

// totalLine is the line that says what the logbook's total came to.
func totalLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "logbook total") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
