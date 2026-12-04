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
	exampleBooks   = 20
	exampleLoans   = 80
	exampleHot     = 60
	exampleWorkers = 4
)

type pattern struct{}

func exampleConfig(salt bool) Config {
	return Config{Seed: exampleSeed, Books: exampleBooks, Loans: exampleLoans, HotPerHund: exampleHot,
		Workers: exampleWorkers, Salt: salt}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A library has 20 books and 80 loan records (book number, borrower).\n")
	b.WriteString("Joining them on the book number puts each title beside its loans.\n")
	b.WriteString("About six in ten of the loans are for one popular book.\n")
	b.WriteString("Four workers share the join, and we count the records each one receives.\n")
	arm(&b, "without salting (every record goes to the worker its book number hashes to)", exampleConfig(false))
	arm(&b, "with salting (loans of a hot book are dealt out, and its "+
		"book record is copied to every worker)", exampleConfig(true))
	b.WriteString("\nWith plain hashing all the loans of one book land on one worker.\n")
	b.WriteString("That worker gets most of the records and the others wait for it.\n")
	b.WriteString("Salting spreads the hot book's loans over all four workers.\n")
	b.WriteString("Its book record is copied to each, so every loan still meets it.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(cfg, 0)
	books, loans := Inputs(sim.NewWorld(cfg.Seed, sim.Options{}).Stream("workload"), cfg)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	if cfg.Salt {
		b.WriteString("  hot books found, by book number: " + keysText(out.HotKeys) + "\n")
	}
	b.WriteString("  records received per worker: " + loadsText(out.Load) + "\n")
	b.WriteString("  busiest worker: " + strconv.FormatInt(slices.Max(out.Load), 10) + " records\n")
	b.WriteString("  extra copies of book records: " + strconv.FormatInt(out.Replicated, 10) + "\n")
	b.WriteString("  joined rows: " + strconv.Itoa(len(out.Pairs)) + "\n")
	b.WriteString("  same rows as checking every pair: " + strconv.FormatBool(SamePairs(out.Pairs, AllPairs(books, loans))) + "\n")
	return b.String(), w
}

func loadsText(load []int64) string {
	parts := make([]string, len(load))
	for i, n := range load {
		parts[i] = strconv.FormatInt(n, 10)
	}
	return strings.Join(parts, " ")
}

func main() { patterncli.Main(pattern{}) }
