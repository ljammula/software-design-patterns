package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("Two paint shops hold tins: north has 60 and south has 40, 100 in all.\n")
	b.WriteString("An auditor counts the stock by reading north, then south.\n")
	b.WriteString("While the count runs, a mover shifts 20 tins from north to south.\n")
	b.WriteString("The database is slow to answer the auditor.\n")
	arm(&b, "without snapshots (each read sees the latest committed value)", Config{})
	arm(&b, "with snapshots (a count reads what was committed when it began)", Config{Snapshots: true})
	b.WriteString("\nThe move committed between the auditor's two reads.\n")
	b.WriteString("Without snapshots the second read saw it and the first had not.\n")
	b.WriteString("With snapshots the count is tied to the commit\n")
	b.WriteString("that was latest at its first read,\n")
	b.WriteString("so both reads come from the same moment.\n")
	b.WriteString("The cost is the old versions kept until no count can still read them.\n")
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
	c := out.Counts[0]
	if !c.Done {
		b.WriteString("  the count did not finish\n")
		return b.String(), w
	}
	b.WriteString("  auditor read north=" + n(c.North) + " south=" + n(c.South) + "\n")
	b.WriteString("  total counted: " + n(c.Total()) + " tins")
	if slices.Contains(out.Pairs, c.Pair()) {
		b.WriteString(": the shops really held these two numbers together\n")
	} else {
		b.WriteString(": the shops never held these two numbers together\n")
	}
	b.WriteString("  most versions held at once: " + n(out.PeakVersions) + ", cleared afterwards: " + n(out.Collected) + "\n")
	return b.String(), w
}

func n(v int64) string { return strconv.FormatInt(v, 10) }

func main() { patterncli.Main(pattern{}) }
