package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed    = 11
	exampleStart   = 256
	exampleUpdates = 50
	exampleBoards  = 200
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	n := func(v int) string { return strconv.Itoa(v) }
	b.WriteString("A recycling centre weighs each delivery and stores it on a page of " + n(RowsPerPage) + " deliveries.\n")
	b.WriteString("A board shows the total kilos for each of " + n(len(Materials)) + " materials.\n")
	b.WriteString("There are " + n(exampleStart) + " deliveries on record. Then " + n(exampleUpdates) +
		" more are weighed or voided,\n")
	b.WriteString("and the board is shown " + n(exampleBoards) + " times, in a mixed order.\n")
	arm(&b, "without a view (each board adds up every delivery page)", false)
	arm(&b, "with a view (the totals are stored and adjusted at each update)", true)
	b.WriteString("\nA board needs one read per delivery page without the view, and " +
		"one read with it.\n")
	b.WriteString("With the view, every weighing or void also reads and rewrites the stored totals.\n")
	b.WriteString("The view moves work from the many reads to the fewer updates.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, view bool) {
	text, _ := armRun(label, view)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, view bool) (string, *sim.World) {
	w := sim.NewWorld(exampleSeed, sim.Options{})
	work := Draw(w.Stream("workload"), exampleStart, exampleUpdates, exampleBoards)
	out, err := Run(w.Disk("centre"), w.Log, Config{View: view, Work: work})
	if err != nil {
		panic(err) // the example config is constant
	}
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  disk operations for the " + n(int64(out.Boards)) + " boards: " + n(out.BoardOps) + "\n")
	b.WriteString("  disk operations for the " + n(int64(out.Updates)) + " updates: " + n(out.UpdateOps) + "\n")
	b.WriteString("  disk operations in all: " + n(out.Ops()) + "\n")
	b.WriteString("  boards showing a wrong total: " + n(int64(out.Wrong)) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
