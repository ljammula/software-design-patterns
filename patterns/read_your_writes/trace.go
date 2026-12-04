package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "read_your_writes"

// Traces records the example's two arms, without and with the parent's check, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a check on the parent's own change", exampleConfig(false)),
		traceArm("with", "with a check on the parent's own change", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: reloadLine(text),
	}
}

// reloadLine is the line that says what the reload showed.
func reloadLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "reload answered") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
