package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed    = 3
	exampleKeys    = 2000
	examplePuts    = 6000
	exampleLookups = 200
	examplePage    = 4096
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	n := strconv.Itoa
	b.WriteString("An apiary keeps one record for each of " + n(exampleKeys) + " hives: " + n(keyBytes) + " bytes of hive number and " + n(valueBytes) + " bytes of weights.\n")
	b.WriteString("A new weighing is appended to a log, so a hive's newest " +
		"record is its last one.\n")
	b.WriteString(n(examplePuts) + " weighings arrive, in random hive order.\n")
	b.WriteString("The disk reads and writes whole pages of " + n(examplePage) + " bytes, " + n(examplePage/recordBytes) + " records to a page.\n")
	b.WriteString("Afterwards the keeper asks for the newest record of " + n(exampleLookups) + " hives.\n")
	arm(&b, armLabel(false), false)
	arm(&b, armLabel(true), true)
	b.WriteString("\nThe log has no order, so the bare log reads back from " +
		"its end until it meets the hive.\n")
	b.WriteString("The index names the page that holds the newest record, so a " +
		"lookup reads that one page.\n")
	b.WriteString("It holds every hive in memory, " + n(indexEntryBytes) + " bytes each.\n")
	b.WriteString("Compaction rewrites the live records and drops the old weighings.\n")
	return b.String()
}

// armLabel names an arm in the example's output and in its trace.
func armLabel(indexed bool) string {
	if indexed {
		return "with a hash index and compaction (hive number to position)"
	}
	return "without an index (the bare log, read back from its end)"
}

func arm(b *strings.Builder, label string, indexed bool) {
	text, _ := armRun(label, indexed)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, indexed bool) (string, *sim.World) {
	w := sim.NewWorld(exampleSeed, sim.Options{})
	work, err := Draw(w.Stream("workload"), exampleKeys, examplePuts, exampleLookups)
	if err != nil {
		panic(err) // the example config is constant
	}
	out, err := Run(w.Disk("log"), w.Log, Config{Indexed: indexed, PageBytes: examplePage, Work: work})
	if err != nil {
		panic(err) // the example config is constant
	}
	var b strings.Builder
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	b.WriteString("\n" + label + "\n")
	b.WriteString("  page reads for the " + n(int64(out.Lookups)) + " lookups: " + n(out.LookupReads) + "\n")
	b.WriteString("  page reads made by compaction: " + n(out.CompactReads) + "\n")
	b.WriteString("  memory held by the index: " + n(out.IndexBytes) + " bytes\n")
	b.WriteString("  pages written to disk, compaction included: " + n(int64(out.PagesWritten)) + "\n")
	b.WriteString("  lookups that returned a wrong or missing record: " + n(int64(out.Wrong)) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
