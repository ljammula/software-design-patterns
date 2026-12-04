package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "two_phase_commit"

// Traces records the example's two arms with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a commit protocol (the desk tells each office in turn)", Config{}),
		traceArm("with", "with two-phase commit (collect votes, log the decision, then tell)", Config{TwoPhase: true}),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: outcomeLine(text),
	}
}

// outcomeLine is the line that says whether both offices reached the same outcome.
func outcomeLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-2])
}
