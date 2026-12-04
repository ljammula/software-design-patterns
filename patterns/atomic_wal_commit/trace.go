package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "atomic_wal_commit"

// Traces records the example's two arms with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a log (each record is written to its page and synced in turn)", Config{}),
		traceArm("with", "with a write-ahead log (log, sync, one commit record, sync, then the pages)", Config{WAL: true}),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: whether every look found one whole scene.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
