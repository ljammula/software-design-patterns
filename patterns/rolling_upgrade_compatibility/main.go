package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("Three air monitors, m1 m2 m3, send each other a " +
		"reading every 25 ms for four rounds.\n")
	b.WriteString("Release 1 sends id and ppm. Release 2 adds a " +
		"site field and reads every message as having one.\n")
	b.WriteString("The operator upgrades one monitor at a time: m3 at " +
		"42 ms, m1 at 62 ms, m2 at 87 ms.\n")
	text, _ := armRun("without compatibility (strict readers)", false)
	b.WriteString("\n" + text)
	text, _ = armRun("with compatibility (tolerant readers)", true)
	b.WriteString("\n" + text)
	b.WriteString("\nBetween 42 and 87 ms the fleet ran both releases at once.\n")
	b.WriteString("A strict reader refused a field it did not know, " +
		"or a field it needed and did not get.\n")
	b.WriteString("A tolerant reader skipped the extra field and filled in " +
		"the missing one, so nothing was refused.\n")
	return b.String()
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, tolerant bool) (string, *sim.World) {
	out, w := Scenario(exampleSeed, exampleConfig(tolerant))
	var b strings.Builder
	b.WriteString(label + "\n")
	b.WriteString("  messages sent: " + strconv.FormatInt(out.Sent, 10) + "\n")
	b.WriteString("  processed: " + strconv.FormatInt(out.Processed, 10) + ", rejected: " + strconv.FormatInt(out.Rejected, 10))
	if out.Processed == out.Sent {
		b.WriteString(": every message processed\n")
	} else {
		b.WriteString(": messages lost\n")
	}
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
