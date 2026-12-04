package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "consistent_hashing"

// Traces records the example's two arms, hash mod N and the ring, with the example's seed. The run
// passes no messages, so a trace holds the placement marks.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without a ring (hash mod N)", Config{Seed: exampleSeed, Nodes: exampleNodes, Keys: KeyCount}),
		traceArm("with", "with a hash ring", Config{Seed: exampleSeed, Nodes: exampleNodes, Keys: KeyCount, Ring: true, VNodes: exampleVNode}),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: movedLine(text),
	}
}

// movedLine is the line that says how many tiles changed server.
func movedLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "changed server") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
