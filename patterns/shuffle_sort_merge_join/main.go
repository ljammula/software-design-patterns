package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed    = 7
	exampleRecords = 40
	exampleWorkers = 4
)

type pattern struct{}

func exampleConfig(merge bool) Config {
	return Config{Seed: exampleSeed, N: exampleRecords, Workers: exampleWorkers, Merge: merge}
}

func (pattern) Example() string {
	n := strconv.Itoa(exampleRecords)
	var b strings.Builder
	b.WriteString("A marathon has " + n + " entries (bib number, runner) and " + n + " finish-mat reads (bib number, time).\n")
	b.WriteString("Joining them on the bib number makes the results sheet.\n")
	b.WriteString("Each runner has one entry and may have several reads.\n")
	b.WriteString("We count key comparisons and the records the busiest worker holds in memory.\n")
	arm(&b, "without a shuffle (one worker compares every entry with every read)", exampleConfig(false))
	arm(&b, "with a shuffle and sort-merge ("+strconv.Itoa(exampleWorkers)+" workers)", exampleConfig(true))
	b.WriteString("\nThe single worker holds every entry and checks each read against all of them.\n")
	b.WriteString("Splitting by bib sends all records of one bib to one worker.\n")
	b.WriteString("Each worker sorts its share, then one pass through both " +
		"sorted lists finds the pairs.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(cfg)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  key comparisons: " + strconv.FormatInt(out.Comparisons, 10) + "\n")
	b.WriteString("  records held by the busiest worker: " + strconv.FormatInt(slices.Max(out.PeakRecords), 10) + "\n")
	b.WriteString("  results sheet rows: " + strconv.Itoa(len(out.Pairs)) + "\n")
	if cfg.Merge {
		same := SamePairs(out.Pairs, referenceRows(cfg))
		b.WriteString("  same rows as the single worker: " + strconv.FormatBool(same) + "\n")
	}
	return b.String(), w
}

// referenceRows are the rows the single worker produces for the same inputs.
func referenceRows(cfg Config) []Pair {
	cfg.Merge = false
	out, _ := Scenario(cfg)
	return out.Pairs
}

func main() { patterncli.Main(pattern{}) }
