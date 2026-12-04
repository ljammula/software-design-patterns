package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed  = 7
	exampleBib   = 12
	exampleLagMs = 40
	exampleMsgMs = 5
)

type pattern struct{}

// exampleClaims have two runners ask for the same bib, 10 ms apart.
func exampleClaims() []Claim { return []Claim{{At: 0, Bib: exampleBib}, {At: 10, Bib: exampleBib}} }

func exampleConfig(log bool) Config { return Config{Log: log, Claims: exampleClaims()} }

// exampleOptions make every message take 5 ms, except the primary's updates to the replica, which take 40.
func exampleOptions() sim.Options {
	return sim.Options{DelayLo: exampleMsgMs, DelayHi: exampleMsgMs, Faults: []sim.Fault{
		sim.Delay(primaryNode, replicaNode, 0, runUntilMs, exampleLagMs, exampleLagMs),
	}}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A fun run gives each runner a bib number, and no two " +
		"runners may hold the same one.\n")
	b.WriteString("Runner 1 asks for bib 12 at 0 ms. Runner 2 asks " +
		"for bib 12 at 10 ms.\n")
	b.WriteString("Every message takes 5 ms, except that the primary's updates to the " +
		"replica take 40 ms.\n")
	b.WriteString("We list what each runner is told, and which bibs went to " +
		"more than one runner.\n")
	arm(&b, "without a log (a runner checks a replica, then asks the primary "+
		"to record its claim)", exampleConfig(false))
	arm(&b, "with a partitioned log (each claim is decided in the order it "+
		"lands in the log)", exampleConfig(true))
	b.WriteString("\nBoth runners read the replica before the primary's news of the first " +
		"claim reached it.\n")
	b.WriteString("Each saw the bib as free, and the primary recorded both claims.\n")
	b.WriteString("In the log, one claim landed first in bib 12's partition, so " +
		"it was decided first.\n")
	b.WriteString("The second claim found the bib taken, and nothing could grant it again.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleOptions())
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	for _, a := range sortedByRunner(out.Answers) {
		verdict := "refused (taken)"
		if a.Granted {
			verdict = "granted"
		}
		b.WriteString("  runner " + strconv.Itoa(a.Runner+1) + ": bib " + strconv.Itoa(a.Bib) + " " + verdict + "\n")
	}
	b.WriteString("  bibs held by more than one runner: " + bibsText(out.DoublyGranted()) + "\n")
	return b.String(), w
}

func sortedByRunner(answers []Answer) []Answer {
	out := make([]Answer, len(answers))
	for _, a := range answers {
		if a.Runner < len(out) {
			out[a.Runner] = a
		}
	}
	return out
}

func bibsText(bibs []int) string {
	if len(bibs) == 0 {
		return "none"
	}
	parts := make([]string, len(bibs))
	for i, b := range bibs {
		parts[i] = strconv.Itoa(b)
	}
	return strings.Join(parts, " ")
}

func main() { patterncli.Main(pattern{}) }
