package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "storage_compute_separation"

// Traces records the example's two arms, machines with their own disks and machines over a shared store, with
// the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without shared storage (each collection lives on one machine's own disk)", exampleConfig(false)),
		traceArm("with", "with shared storage (every collection lives in one store that all machines read)", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: the mean time to answer a read.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
