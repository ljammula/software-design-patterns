package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed     = 7
	exampleWindows  = 6
	exampleLateness = 300
)

type pattern struct{}

// exampleFaults slow hut-2's link to the desk for 300 ms: each reading takes 150 to 250 ms to arrive.
func exampleFaults() []sim.Fault {
	return []sim.Fault{sim.Delay("hut-2", deskNode, 100, 400, 150, 250)}
}

func exampleConfig(eventTime bool) Config {
	return Config{Windows: exampleWindows, EventTime: eventTime, LatenessMs: exampleLateness}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("Three mountain huts, hut-1 to hut-3, send rain-gauge readings to a weather desk.\n")
	b.WriteString("Each reading carries the time the gauge took it. The " +
		"desk counts them in windows of 100 ms.\n")
	b.WriteString("From 100 ms to 400 ms the radio link from hut-2 is slow:\n")
	b.WriteString("its readings take 150 to 250 ms to arrive.\n")
	arm(&b, "without event time (windows by arrival)", exampleConfig(false))
	arm(&b, "with event time and a watermark (allowed lateness 300 ms)", exampleConfig(true))
	b.WriteString("\nThe slow hut's readings arrived after their window had ended.\n")
	b.WriteString("Counting by arrival put each one in whichever window it reached the desk.\n")
	b.WriteString("The watermark is the oldest time every hut has reported past,\n")
	b.WriteString("so the desk held each window open until the slow hut had caught up.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleFaults())
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	for _, e := range out.Emitted {
		line := "  window " + strconv.Itoa(e.Window) + " emitted at " + strconv.FormatInt(e.AtMs, 10) + " ms: counted " +
			strconv.FormatInt(e.Count, 10) + ", true " + strconv.FormatInt(out.True[e.Window], 10)
		if e.Count != out.True[e.Window] {
			line += ": wrong"
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("  windows with the true count: " + strconv.Itoa(Right(*out)) + " of " + strconv.Itoa(len(out.Emitted)) + " emitted\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
