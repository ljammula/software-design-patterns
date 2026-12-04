package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed    = 7
	exampleEnd     = 4000
	exampleWriteAt = 225
)

var exampleScenario = Scenario{WriteAt: exampleWriteAt, SlowPerThousand: 100}

type pattern struct{}

// exampleFaults cut the display off from the server from 215 ms to 515 ms.
func exampleFaults() []sim.Fault {
	return []sim.Fault{sim.Partition(server, display, 215, 515)}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A museum's lobby display shows the visitor limit, 80, copied from the office server.\n")
	b.WriteString("At 225 ms an inspector lowers the limit to 60 and the server answers her.\n")
	b.WriteString("The display looks at its copy every 50 ms until 3000 ms.\n")
	b.WriteString("From 215 ms to 515 ms the display cannot reach the server,\n")
	b.WriteString("and its clock loses 100 ms in every 1000.\n")
	arm(&b, "without leases (the display keeps its copy until told otherwise)", Config{})
	arm(&b, "with leases (1000 ms term, the server waits 150 ms more than the term)", Config{Lease: true, AllowanceMs: 150})
	b.WriteString("\nThe server's message telling the display to drop its copy was lost.\n")
	b.WriteString("Without a lease nothing ever told the display to stop showing the old limit.\n")
	b.WriteString("With a lease the server held the change until the display's copy had run out,\n")
	b.WriteString("so the inspector's answer came much later, and no read after it " +
		"showed the old limit.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Simulate(exampleSeed, cfg, exampleScenario, exampleFaults(), exampleEnd, 0)
	reads, stale, none := AfterAck(*out)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  inspector's answer arrived at " + strconv.FormatInt(out.AckAt, 10) + " ms\n")
	b.WriteString("  reads that started after the answer: " + strconv.Itoa(reads) + "\n")
	b.WriteString("  showing the old limit: " + strconv.Itoa(stale) + "\n")
	b.WriteString("  with no answer: " + strconv.Itoa(none) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
