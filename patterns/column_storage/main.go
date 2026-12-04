package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed    = 6
	exampleRows    = 12000
	exampleCols    = 12
	exampleShare   = 100 // of every thousand rows, the share the aggregate covers
	exampleFetches = 20
	examplePage    = 4096
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	n := strconv.Itoa
	b.WriteString("A swimming meet records " + n(exampleRows) + " results. Each result is " + n(exampleCols) + " numbers of " + n(valueBytes) + " bytes:\n")
	b.WriteString("such as the heat, the lane and the splits, with the final time last.\n")
	b.WriteString("Results are kept in the order they were swum, " + n(groupRows) + " to a heat.\n")
	b.WriteString("The disk reads and writes whole pages of " + n(examplePage) + " bytes.\n")
	b.WriteString("The timekeeper adds up the final time of " + n(exampleRows*exampleShare/1000) + " results in a row,\n")
	b.WriteString("then pulls up " + n(exampleFetches) + " whole results at random to print.\n")
	arm(&b, armLabel(false), false)
	arm(&b, armLabel(true), true)
	b.WriteString("\nWith whole results in a page, adding up one number still reads all " + n(exampleCols) + " numbers of every result.\n")
	b.WriteString("With a file for each column, only the final time's pages are read.\n")
	b.WriteString("A column that repeats, such as the heat, is stored as runs " +
		"and takes less room.\n")
	b.WriteString("Pulling up a whole result needs one page from every column file, " +
		"so it reads more.\n")
	return b.String()
}

// armLabel names an arm in the example's output and in its trace.
func armLabel(column bool) string {
	if column {
		return "with column storage (a file for each column, repeats stored as runs)"
	}
	return "without column storage (whole results packed in pages)"
}

func arm(b *strings.Builder, label string, column bool) {
	text, _ := armRun(label, column)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, column bool) (string, *sim.World) {
	w := sim.NewWorld(exampleSeed, sim.Options{})
	t := Draw(w.Stream("workload"), exampleRows, exampleCols)
	q := DrawQuery(w.Stream("workload"), t, exampleShare, exampleFetches)
	out, err := Run(w.Disk("meet"), w.Log, Config{Column: column, PageBytes: examplePage, Table: t, Query: q})
	if err != nil {
		panic(err) // the example config is constant
	}
	var b strings.Builder
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	b.WriteString("\n" + label + "\n")
	b.WriteString("  bytes read to add up the final time of " + n(int64(q.To-q.From)) + " results: " + n(out.AggBytes) + "\n")
	b.WriteString("  bytes read to pull up " + n(int64(len(q.Fetch))) + " whole results: " + n(out.FetchBytes) + "\n")
	b.WriteString("  bytes stored on disk: " + n(out.StoredBytes) + "\n")
	b.WriteString("  answers that differed from the table's own: " + n(int64(out.Wrong)) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
