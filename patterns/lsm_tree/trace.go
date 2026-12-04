package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "lsm_tree"

// Traces records the example's two arms, the B-tree run and the LSM run, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", armLabel(false), false),
		traceArm("with", armLabel(true), true),
	}
}

func traceArm(scenario, label string, arg bool) patterncli.TraceRun {
	text, w := armRun(label, arg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: lastLine(text),
	}
}

// lastLine is the final line of the arm's block: how many lookups returned a wrong value.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
