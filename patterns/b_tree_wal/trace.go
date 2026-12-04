package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "b_tree_wal"

// Traces records the example's two arms, pages in place and with a write-ahead log, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a log (pages written in place)", false),
		traceArm("with", "with a write-ahead log", true),
	}
}

func traceArm(scenario, label string, useLog bool) patterncli.TraceRun {
	text, w := armRun(label, useLog)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: foundLine(text),
	}
}

// foundLine is the line that says how many acknowledged parcels the lookups found after the restart.
func foundLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "found after restart") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
