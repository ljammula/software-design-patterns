package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "tail_latency_hedging"

// Traces records the example's two arms, plain fan-out and hedged fan-out, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without hedging", exampleConfig(false)),
		traceArm("with", "with hedging", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: readyLine(text),
	}
}

// readyLine is the line that says when the page was ready.
func readyLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "page ") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
