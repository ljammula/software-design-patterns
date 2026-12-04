package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const patternID = "event_time_watermarks"

// Traces records the example's two arms, windows by arrival and windows by event time, with the example's
// seed. The huts send hundreds of ticks, so the trace keeps marks, the link fault and each window's result.
func (pattern) Traces() []patterncli.TraceRun {
	return []patterncli.TraceRun{
		traceArm("without", "without event time", exampleConfig(false)),
		traceArm("with", "with event time and a watermark", exampleConfig(true)),
	}
}

func traceArm(scenario, label string, cfg Config) patterncli.TraceRun {
	text, w := armRun(label, cfg)
	return patterncli.TraceRun{
		Pattern: patternID, Scenario: scenario, Seed: exampleSeed, World: w,
		Stdout: text, Outcome: rightLine(text),
	}
}

// rightLine is the line that says how many windows carry the true count.
func rightLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "true count") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}
