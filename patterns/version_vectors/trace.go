package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "version_vectors"

// Traces records the example's two arms, without and with version vectors, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without version vectors (the later clock stamp wins)", exampleConfig(false)),
		traceArm("with", "with version vectors", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: reportLine(text),
	}
}

// reportLine is the line that says whether a conflict was reported.
func reportLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "a conflict was reported") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
