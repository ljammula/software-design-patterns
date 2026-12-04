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
	b.WriteString("A campsite water tank holds up to 1000 litres and starts at 500.\n")
	b.WriteString("A valve sensor reports eight moves: a refill adds litres, " +
		"a draw takes them away.\n")
	b.WriteString("The first release of the store has a bug: it " +
		"drops any draw of 100 litres or more as sensor " +
		"noise.\n")
	b.WriteString("After five moves the operator deploys a fixed release; at " +
		"400 ms a reader asks for the level.\n")
	text, _ := armRun("without an event log (level updated in place)", false)
	b.WriteString("\n" + text)
	text, _ = armRun("with an event log (every move kept, level rebuilt by replay)", true)
	b.WriteString("\n" + text)
	b.WriteString("\nThe buggy release dropped the draws of 150 and 180 " +
		"litres, so its level ran too high.\n")
	b.WriteString("Each later move was added to that wrong level, and " +
		"the fix could not see the dropped draws.\n")
	b.WriteString("The log still held all eight moves, so folding them " +
		"with the fixed rules gave the true level.\n")
	return b.String()
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, keep bool) (string, *sim.World) {
	out, w := Scenario(exampleSeed, exampleConfig(keep))
	var b strings.Builder
	b.WriteString(label + "\n")
	truth := Fold(BugNone, out.Delivered)
	b.WriteString("  records kept: " + strconv.FormatInt(out.Records, 10) + "\n")
	b.WriteString("  reader sees " + strconv.FormatInt(out.Level, 10) + " litres; true level " + strconv.FormatInt(truth, 10))
	if out.Level == truth {
		b.WriteString(": correct\n")
	} else {
		b.WriteString(": wrong\n")
	}
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
