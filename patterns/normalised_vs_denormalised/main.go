package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed    = 11
	exampleSingers = 6
	exampleEntries = 300
	exampleViews   = 1000
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	n := func(v int) string { return strconv.Itoa(v) }
	b.WriteString("A choir keeps a register of " + n(exampleEntries) + " attendance entries for " + n(exampleSingers) + " singers.\n")
	b.WriteString("Each register page shows " + n(PageEntries) + " entries, with the singer's name beside each.\n")
	b.WriteString("We show " + n(exampleViews) + " pages. After the 500th one, a singer changes name.\n")
	arm(&b, "without a copy (each entry holds a singer number)", false)
	arm(&b, "with the name copied into each entry", true)
	b.WriteString("\nEvery page needs one read per entry, with or without the copy.\n")
	b.WriteString("Without the copy, each page also reads the page of every different singer it shows.\n")
	b.WriteString("With the copy, a rename must find and rewrite every entry that holds " +
		"the old name.\n")
	b.WriteString("The copy pays once per rename and saves on every page shown.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, copyName bool) {
	text, _ := armRun(label, copyName)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, copyName bool) (string, *sim.World) {
	w := sim.NewWorld(exampleSeed, sim.Options{})
	work := Draw(w.Stream("workload"), exampleSingers, exampleEntries, exampleViews)
	out, err := Run(w.Disk("register"), w.Log, Config{Copy: copyName, Work: work})
	if err != nil {
		panic(err) // the example config is constant
	}
	var b strings.Builder
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	b.WriteString("\n" + label + "\n")
	b.WriteString("  disk reads by the " + n(int64(out.Views)) + " pages: " + n(out.ViewReads) + "\n")
	b.WriteString("  disk operations for the rename: " + n(out.RenameReads+out.RenameWrites) + "\n")
	b.WriteString("  disk operations in all: " + n(out.Ops()) + "\n")
	b.WriteString("  names shown wrong: " + n(int64(out.Stale)) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
