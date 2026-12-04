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
	b.WriteString("A canal office lets the farms draw at most 100 units of water a day.\n")
	b.WriteString("Orchard has 45 units and Paddock has 35: 80 in all.\n")
	b.WriteString("Each farm reads both allotments. If its own raise of 15 still fits,\n")
	b.WriteString("it writes only its own row. The two farms start 2 ms apart.\n")
	arm(&b, "without read tracking (snapshot isolation alone)", Config{})
	arm(&b, "with read tracking (serializable snapshot isolation)", Config{Track: true})
	b.WriteString("\nEach farm read the total and changed a different row,\n")
	b.WriteString("so the two writes never touched the same row.\n")
	b.WriteString("Snapshot isolation only refuses two writes to one row, so it let both commit.\n")
	b.WriteString("Read tracking noticed that each farm had read the row the other wrote.\n")
	b.WriteString("It aborted the later commit; that farm started again, saw 95 and declined.\n")
	b.WriteString("The cost is the aborted attempt and the read sets the office keeps.\n")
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
	for i, f := range exampleFarms() {
		b.WriteString("  " + f.Name + ": " + describe(out.Results[i], f) + "\n")
	}
	last := out.Totals[len(out.Totals)-1]
	b.WriteString("  total allotted: " + itoa(last) + " of " + itoa(capacity))
	if Correct(*out) {
		b.WriteString(": the limit held after every commit\n")
	} else {
		b.WriteString(": the limit was broken\n")
	}
	return b.String(), w
}

// describe is one farm's line: what it did and what it read on its last attempt.
func describe(r Result, f Farm) string {
	text := "declined"
	switch {
	case r.GaveUp:
		text = "gave up"
	case r.Granted:
		text = "granted +" + itoa(f.Want)
	}
	text += " (read a total of " + itoa(r.ReadTotal) + ")"
	if r.Aborts > 0 {
		text += ", aborted " + itoa(r.Aborts) + " time"
	}
	return text
}

func main() { patterncli.Main(pattern{}) }
