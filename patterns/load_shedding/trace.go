package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "load_shedding"

// Traces records the example's two arms, the unbounded queue and the bounded one, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without load shedding (the counter queues every customer)", exampleConfig(false)),
		traceArm("with", "with load shedding (the counter turns a customer away when 5 are queued)", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: outcomeLine(text),
	}
}

// outcomeLine is the arm's three result lines on one line, the heading left out.
func outcomeLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	parts := make([]string, 0, 3)
	for _, l := range lines[len(lines)-3:] {
		parts = append(parts, strings.TrimSpace(l))
	}
	return strings.Join(parts, "; ")
}
