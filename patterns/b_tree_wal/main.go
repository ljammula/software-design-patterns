package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed    = 23
	exampleCrashAt = 25 // the crash hits the 26th disk operation
	exampleKeys    = 36
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A depot indexes " + strconv.Itoa(exampleKeys) + " parcel numbers in a tiny B-tree on disk:\n")
	b.WriteString("a page holds four keys, and a full page splits in two.\n")
	b.WriteString("One parcel number is stored every 4 ms.\n")
	b.WriteString("The server loses power at its 26th disk operation and restarts a moment later.\n")
	b.WriteString("Afterwards we reopen the disk alone\n")
	b.WriteString("and look up every parcel the server had acknowledged.\n")
	arm(&b, "without a log (pages written in place)", false)
	arm(&b, "with a write-ahead log", true)
	b.WriteString("\nThe crash came as a page split was about to be synced.\n")
	b.WriteString("A split writes four pages: the old page, the new page,\n")
	b.WriteString("the parent and the page that records the root.\n")
	b.WriteString("Pages not yet synced survive a crash one by one,\n")
	b.WriteString("so without a log only some of the four were on disk.\n")
	b.WriteString("The log holds all four new pages in one record,\n")
	b.WriteString("synced before any page changes, and recovery writes them again.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, useLog bool) {
	text, _ := armRun(label, useLog)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, useLog bool) (string, *sim.World) {
	keys := Keys(sim.NewWorld(exampleSeed, sim.Options{}).Stream("workload"), exampleKeys)
	out, w := Scenario(exampleSeed, Config{Log: useLog, Keys: keys}, []int64{exampleCrashAt}, false)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  parcels acknowledged: " + strconv.Itoa(len(out.Acked)) + "\n")
	b.WriteString("  found after restart: " + strconv.Itoa(out.Found) + " of " + strconv.Itoa(len(out.Acked)) + "\n")
	b.WriteString("  pages no parent points to: " + strconv.FormatInt(out.Orphans, 10) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
