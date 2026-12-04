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
	b.WriteString("A print shop takes rush jobs at its main desk, which copies each job\n")
	b.WriteString("to two back desks, east and west. A client sends jobs 1, 2 and 3.\n")
	b.WriteString("The main desk crashes at 100 ms. A manager hears no more heartbeats from it\n")
	b.WriteString("and promotes a back desk. At 300 ms the client asks\n")
	b.WriteString("the desk now in charge which jobs it holds.\n")
	b.WriteString("Copies from the main desk reach east late,\n")
	b.WriteString("and west is slow to answer the manager.\n")
	arm(&b, "without safeguards (acknowledge at once, promote the first desk to answer)", Config{})
	arm(&b, "with safeguards (acknowledge after a back desk has the job, promote the longest log)",
		Config{AckAfterFollower: true, PromoteLongest: true})
	b.WriteString("\nThe main desk acknowledged each job before any back desk held it.\n")
	b.WriteString("East answered first, holding no jobs yet, and the manager took the first answer.\n")
	b.WriteString("Waiting for a back desk to hold a job before acknowledging it\n")
	b.WriteString("and promoting the desk with the longest log keep every acknowledged job.\n")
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
	b.WriteString("  jobs acknowledged: " + seqs(out.Acked) + "\n")
	b.WriteString("  desk promoted: " + out.Leader + "\n")
	if !out.Checked {
		b.WriteString("  the desk in charge did not answer\n")
		return b.String(), w
	}
	b.WriteString("  acknowledged jobs missing from it: " + seqs(out.Lost) + "\n")
	return b.String(), w
}

// seqs lists sequence numbers in order, or "none".
func seqs(s []int64) string {
	if len(s) == 0 {
		return "none"
	}
	parts := make([]string, len(s))
	for i, n := range slices.Sorted(slices.Values(s)) {
		parts[i] = strconv.FormatInt(n, 10)
	}
	return strings.Join(parts, " ")
}

func main() { patterncli.Main(pattern{}) }
