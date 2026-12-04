package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "fan_out_on_write"

// Traces records the example's two arms, asking each channel when an inbox opens and copying each notice into
// the inboxes, with the example's seed.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without fan-out on write (an inbox asks each subscribed channel when it is opened)", exampleConfig(false)),
		traceArm("with", "with fan-out on write (each notice is copied into every subscriber's inbox)", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: outcomeLine(text),
	}
}

// outcomeLine is the arm's last two lines on one line: the store writes per notice and the operations in all.
func outcomeLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-2]) + "; " + strings.TrimSpace(lines[len(lines)-1])
}
