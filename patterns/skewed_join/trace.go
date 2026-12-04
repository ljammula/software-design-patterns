package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "skewed_join"

// Traces records the example's two arms, plain hashing and salting, with the example's seed. The records are too many to trace,
// so the trace keeps the marks and each worker's result.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without salting", exampleConfig(false)),
		traceArm("with", "with salting", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: busiestLine(text),
	}
}

// busiestLine is the line that says how many records the busiest worker received.
func busiestLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "busiest worker") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
