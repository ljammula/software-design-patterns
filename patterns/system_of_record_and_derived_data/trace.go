package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "system_of_record_and_derived_data"

// Traces records the example's two arms, the app writing both stores and the index built from the log, with the
// example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a change log (the app writes the database, then the search index)", exampleConfig(false)),
		traceArm("with", "with a change log (the search index is built from the database's log)", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: whether the index matches the database.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
