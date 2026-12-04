package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A film crew needs two permits: a road closure from the roads office\n")
	b.WriteString("and a filming permit from the parks office. A desk asks both.\n")
	b.WriteString("The shoot needs both permits or neither.\n")
	b.WriteString("Answers from the roads office are slow, and the desk crashes at 25 ms\n")
	b.WriteString("and restarts at 85 ms.\n")
	arm(&b, "without a commit protocol (the desk tells each office in turn)", Config{})
	arm(&b, "with two-phase commit (collect votes, log the decision, then tell)", Config{TwoPhase: true})
	b.WriteString("\nWithout a protocol the desk had told only the roads office when it crashed.\n")
	b.WriteString("It kept no record, so after the restart nothing told the parks office.\n")
	b.WriteString("With two-phase commit the desk crashed before it logged a decision.\n")
	b.WriteString("On restart it found none and aborted, so both offices ended the same way.\n")
	b.WriteString("The cost is that the offices sat prepared, unable to decide,\n")
	b.WriteString("until the desk came back.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  roads office: " + permit(out.Final[0]) + "\n")
	b.WriteString("  parks office: " + permit(out.Final[1]) + "\n")
	if Correct(*out) {
		b.WriteString("  both offices reached the same outcome: yes\n")
	} else {
		b.WriteString("  both offices reached the same outcome: no\n")
	}
	b.WriteString("  longest wait prepared and undecided: " + itoa(BlockedMs(*out, runUntilMs)) + " ms\n")
	return b.String(), w
}

func permit(state string) string {
	if applied(state) {
		return "permit granted"
	}
	return "no permit"
}

func main() { patterncli.Main(pattern{}) }
