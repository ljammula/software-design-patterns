package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed   = 7
	exampleSheets = 5
	crashAtMs     = 90
	restartAtMs   = 350
)

type pattern struct{}

func exampleConfig(publish bool) Config {
	return Config{Publish: publish, Sheets: exampleSheets, ReadAt: []int64{260, 700}}
}

// exampleFaults crash the job part-way through its first attempt and bring it back later.
func exampleFaults() []sim.Fault { return []sim.Fault{sim.Crash(jobNode, crashAtMs, restartAtMs)} }

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A trail guide has 5 sheets, all from edition 1. A nightly " +
		"job builds edition 2.\n")
	b.WriteString("The job crashes at 90 ms, after a few sheets, and is " +
		"restarted at 350 ms.\n")
	b.WriteString("It then starts again from the first sheet.\n")
	b.WriteString("A reader fetches all five sheets at 260 ms and again at 700 ms.\n")
	arm(&b, "without immutable output (the job overwrites the sheets in place)", exampleConfig(false))
	arm(&b, "with immutable output (the job writes a new folder, then moves a "+
		"pointer to it)", exampleConfig(true))
	b.WriteString("\nOverwriting in place changes the sheets the reader sees one at a time.\n")
	b.WriteString("A crash stops the job with some sheets new and the rest " +
		"old, and readers see that mix.\n")
	b.WriteString("A new folder is invisible until the pointer moves, and the pointer " +
		"moves only after the last sheet.\n")
	b.WriteString("So a crashed run leaves the old edition in place, and the " +
		"rerun can start over.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleFaults(), 0)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	whole := 0
	for _, r := range out.Reads {
		b.WriteString("  read at " + strconv.FormatInt(r.At, 10) + " ms, editions of sheets 1 to 5: " + editionsText(r.Editions))
		if r.Whole() {
			whole++
			b.WriteString("\n")
		} else {
			b.WriteString(": mixed\n")
		}
	}
	b.WriteString("  reads that saw one whole edition: " + strconv.Itoa(whole) + " of " + strconv.Itoa(len(cfg.ReadAt)) + "\n")
	return b.String(), w
}

func editionsText(eds []int64) string {
	parts := make([]string, len(eds))
	for i, e := range eds {
		parts[i] = strconv.FormatInt(e, 10)
	}
	return strings.Join(parts, " ")
}

func main() { patterncli.Main(pattern{}) }
