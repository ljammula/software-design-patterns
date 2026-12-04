package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed    = 4
	exampleRuns    = 8
	examplePerRun  = 1000
	exampleLookups = 600
	exampleHits    = 100 // stored keys among every thousand lookups
	exampleBits    = 8
	examplePage    = 4096
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	n := strconv.Itoa
	b.WriteString("A maritime museum keeps its shipwreck finds in " + n(exampleRuns) + " drawers.\n")
	b.WriteString("Each drawer holds " + n(examplePerRun) + " finds in find-number order: " + n(keyBytes) + " bytes of number and " + n(valueBytes) + " bytes of notes.\n")
	b.WriteString("The disk reads whole pages of " + n(examplePage) + " bytes. In memory the museum keeps the first number of each page.\n")
	b.WriteString("Visitors ask " + n(exampleLookups) + " times for a find by number.\n")
	b.WriteString("Only " + n(exampleLookups*exampleHits/1000) + " of those numbers were ever catalogued.\n")
	arm(&b, armLabel(false), false)
	arm(&b, armLabel(true), true)
	b.WriteString("\nWithout a filter the only way to learn that a drawer lacks " +
		"a number is to read its page.\n")
	b.WriteString("A Bloom filter answers \"certainly not here\" from memory, so the page is never read.\n")
	b.WriteString("Sometimes it answers \"maybe\" for a number the drawer lacks, and then " +
		"the read is wasted.\n")
	b.WriteString("It never says \"not here\" for a number the drawer holds.\n")
	return b.String()
}

// armLabel names an arm in the example's output and in its trace.
func armLabel(bloom bool) string {
	if bloom {
		return "with a Bloom filter for each drawer (" + strconv.Itoa(exampleBits) + " bits for every find)"
	}
	return "without a filter (read the page that could hold the number)"
}

func arm(b *strings.Builder, label string, bloom bool) {
	text, _ := armRun(label, bloom)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, bloom bool) (string, *sim.World) {
	w := sim.NewWorld(exampleSeed, sim.Options{})
	work := Draw(w.Stream("workload"), exampleRuns, examplePerRun, exampleLookups, exampleHits)
	out, err := Run(w.Disk("drawers"), w.Log, Config{Bloom: bloom, BitsPerKey: exampleBits, PageBytes: examplePage, Work: work})
	if err != nil {
		panic(err) // the example config is constant
	}
	var b strings.Builder
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	b.WriteString("\n" + label + "\n")
	b.WriteString("  page reads for the " + n(int64(out.Lookups)) + " lookups: " + n(out.LookupReads) + "\n")
	b.WriteString("  of those, pages that did not hold the number: " + n(out.Wasted) + "\n")
	b.WriteString("  pages read for every 1000 drawers that lacked the number: " + n(FalsePositivePerThousand(out)) + "\n")
	b.WriteString("  memory held by the filters: " + n(out.FilterBytes) + " bytes\n")
	b.WriteString("  lookups answered wrongly: " + n(int64(out.Wrong)) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
