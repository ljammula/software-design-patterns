package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

var exampleIntents = []int64{4, 3}

// exampleFaults: the logbook crashes 15 ms into the first intent, after storing it and before answering; every
// answer to the second intent that starts in the first 70 ms of its window is lost.
func exampleFaults() []sim.Fault {
	return []sim.Fault{
		sim.Crash(logbookNode, 15, 115),
		sim.Drop(logbookNode, phoneNode, intentGapMs, intentGapMs+70, 1000),
	}
}

func exampleConfig(dedup bool) Config { return Config{Intents: exampleIntents, Dedup: dedup} }

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A hiking app tells a trail office's logbook to add " +
		"kilometres to a hiker's total.\n")
	b.WriteString("The hiker logs 4 km, then 3 km, so the " +
		"total should be 7 km.\n")
	b.WriteString("The app resends a request when no answer arrives within 80 ms.\n")
	b.WriteString("The logbook stores a request 20 ms before it answers it.\n")
	b.WriteString("Part way through, the logbook crashes and restarts, and one " +
		"of its answers is lost.\n")
	arm(&b, "without a request id", exampleConfig(false))
	arm(&b, "with the request id stored in the same write", exampleConfig(true))
	b.WriteString("\nThe app cannot tell a lost request from a lost " +
		"answer, so it resends either.\n")
	b.WriteString("Without an id, the logbook added each resend again.\n")
	b.WriteString("With the id in the same write as the total, " +
		"a repeat found its stored answer\n")
	b.WriteString("and added nothing.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleFaults())
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  logbook total: " + strconv.FormatInt(out.Final, 10) + " km\n")
	b.WriteString("  additions made: " + strconv.FormatInt(out.Applied, 10) + " for " + strconv.Itoa(len(cfg.Intents)) + " requests\n")
	b.WriteString("  repeats answered from a stored reply: " + strconv.FormatInt(out.Repeats, 10) + "\n")
	b.WriteString("  total is the sum of what the hiker logged: " + strconv.FormatBool(out.Final == out.Intended) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
