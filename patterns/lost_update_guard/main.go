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
	b.WriteString("A plant nursery's board shows 12 seedling pots ready (version 1).\n")
	b.WriteString("Two helpers each read the board, add their own pots\n")
	b.WriteString("and write the new total back.\n")
	b.WriteString("Ana adds 3 and Ben adds 4. They start 2 ms apart.\n")
	arm(&b, "without a check (the board stores every write it gets)", Config{})
	arm(&b, "with a version check (a write from an old version is refused)", Config{Guard: true})
	b.WriteString("\nBoth helpers read version 1 before either write reached the board.\n")
	b.WriteString("Without a check, the second write to arrive replaced the first one's total.\n")
	b.WriteString("With the check, the board refused it because the version had moved on.\n")
	b.WriteString("That helper read again and added its pots to the new total.\n")
	b.WriteString("The cost is one more read and one more write.\n")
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
	b.WriteString("  updates acknowledged: " + itoa(int64(len(out.Acked))) + "\n")
	if cfg.Guard {
		b.WriteString("  refused writes read again: " + itoa(out.Retries) + "\n")
	}
	b.WriteString("  board shows " + itoa(out.Final) + " pots; the acknowledged updates add up to " + itoa(out.Expected()) + "\n")
	b.WriteString("  pots lost: " + itoa(out.Expected()-out.Final) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
