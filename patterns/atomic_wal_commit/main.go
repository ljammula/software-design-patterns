package main

import (
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A stage lighting board stores a scene in three records: left, centre and right.\n")
	b.WriteString("An operator sets scenes 1, 2 and 3, 30 ms apart.\n")
	b.WriteString("Each change rewrites all three records and is acknowledged when it is durable.\n")
	b.WriteString("The board's disk fails during its 15th operation, and the board restarts.\n")
	arm(&b, "without a log (each record is written to its page and synced in turn)", Config{})
	arm(&b, "with a write-ahead log (log, sync, one commit record, sync, then the pages)", Config{WAL: true})
	b.WriteString("\nWithout a log the failure came between two of the three record writes.\n")
	b.WriteString("The first was on disk and the others were not,\n")
	b.WriteString("and nothing marked the update unfinished.\n")
	b.WriteString("With a log the update counts only once its commit record is on disk.\n")
	b.WriteString("Recovery redid the updates that had a commit record and dropped the rest.\n")
	b.WriteString("The cost is every record written twice,\n")
	b.WriteString("once to the log and once to its page.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  scenes acknowledged: " + joinScenes(out.Acked) + "\n")
	for _, c := range out.Checks {
		if c.Restart {
			b.WriteString("  after the restart the records read " + state(c) + recovery(c, cfg) + "\n")
		}
	}
	last := out.Checks[len(out.Checks)-1]
	b.WriteString("  at the end the records read " + state(last) + "\n")
	if Correct(*out) {
		b.WriteString("  every look found one whole scene: yes\n")
	} else {
		b.WriteString("  every look found one whole scene: no\n")
	}
	return b.String(), w
}

func state(c Check) string {
	return itoa(c.State[0]) + ", " + itoa(c.State[1]) + ", " + itoa(c.State[2])
}

// recovery says what the log scan did, for an arm that has a log.
func recovery(c Check, cfg Config) string {
	if !cfg.WAL {
		return ""
	}
	return " (recovery redid " + itoa(int64(c.Redone)) + ", dropped " + itoa(int64(c.Dropped)) + ")"
}

func joinScenes(scenes []int64) string {
	if len(scenes) == 0 {
		return "none"
	}
	parts := make([]string, len(scenes))
	for i, s := range scenes {
		parts[i] = itoa(s)
	}
	return strings.Join(parts, ", ")
}

func main() { patterncli.Main(pattern{}) }
