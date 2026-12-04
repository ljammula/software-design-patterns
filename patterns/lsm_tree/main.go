package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed     = 5
	exampleKeyspace = 2000
	examplePuts     = 4000
	exampleLookups  = 500
	examplePage     = 4096
	exampleValue    = 32
	exampleMemtable = 64
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	n := strconv.Itoa
	b.WriteString("A birdwatching club logs " + n(examplePuts) + " sightings, each " + n(keyBytes) + " bytes of sighting number and " + n(exampleValue) + " bytes of notes.\n")
	b.WriteString("Sighting numbers arrive in random order, so each one lands in a different place.\n")
	b.WriteString("The disk reads and writes whole pages of " + n(examplePage) + " bytes.\n")
	b.WriteString("Afterwards the club looks up " + n(exampleLookups) + " sightings it logged.\n")
	arm(&b, armLabel(false), false)
	arm(&b, armLabel(true), true)
	b.WriteString("\nThe B-tree rewrites a whole page to change one " + n(entryBytes(exampleValue)) + "-byte sighting.\n")
	b.WriteString("The LSM tree collects " + n(exampleMemtable) + " sightings in memory and writes them as one sorted run.\n")
	b.WriteString("Merging rewrites each sighting a few more times, far fewer than a page each.\n")
	b.WriteString("A lookup may have to check several runs, so it reads more pages.\n")
	return b.String()
}

// armLabel names an arm in the example's output and in its trace.
func armLabel(lsm bool) string {
	if lsm {
		return "with an LSM tree (memtable of " + strconv.Itoa(exampleMemtable) + " sightings, sorted runs, merging)"
	}
	return "without an LSM tree (B-tree changed in place, with a log)"
}

func arm(b *strings.Builder, label string, lsm bool) {
	text, _ := armRun(label, lsm)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, lsm bool) (string, *sim.World) {
	w := sim.NewWorld(exampleSeed, sim.Options{})
	work := Draw(w.Stream("workload"), exampleKeyspace, examplePuts, exampleLookups)
	cfg := Config{LSM: lsm, PageBytes: examplePage, ValueBytes: exampleValue, MemtableKeys: exampleMemtable, Work: work}
	out, err := Run(w.Disk("tree"), w.Log, cfg)
	if err != nil {
		panic(err) // the example config is constant
	}
	var b strings.Builder
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	b.WriteString("\n" + label + "\n")
	b.WriteString("  bytes written for every 1000 bytes stored: " + n(PerThousandStored(out)) + "\n")
	b.WriteString("  page reads for the " + n(int64(out.Lookups)) + " lookups: " + n(out.LookupReads) + "\n")
	b.WriteString("  lookups that returned a wrong or missing value: " + n(int64(out.Wrong)) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
