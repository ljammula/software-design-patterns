package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed = 7
	exampleEnd  = 1000
)

type pattern struct{}

// exampleFaults set tower-2's clock 120 ms behind the others and tower-3's 80 ms ahead.
func exampleFaults() []sim.Fault {
	return []sim.Fault{sim.Skew("tower-2", -120), sim.Skew("tower-3", 80)}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("Three lifeguard towers record a rescue, each event caused by the one before:\n")
	b.WriteString("tower-1 raises an alarm, tower-2 sends a boat, tower-3 reaches the swimmer, " +
		"tower-1 closes the alarm.\n")
	b.WriteString("Each tower tells the next by radio, which takes 1 to 10 ms,\n")
	b.WriteString("and the crew records its event 30 ms after the message arrives.\n")
	b.WriteString("A board sorts the recorded events by their stamps.\n")
	b.WriteString("tower-2's clock is 120 ms behind and tower-3's is 80 ms ahead.\n")
	arm(&b, "without logical clocks (each tower stamps with its own clock)", Config{})
	arm(&b, "with logical clocks (each tower stamps with a Lamport counter)", Config{Lamport: true})
	b.WriteString("\nA clock that is behind stamps its event earlier than the event that caused it.\n")
	b.WriteString("A Lamport counter jumps past the stamp on the message it receives,\n")
	b.WriteString("so an effect always gets a larger stamp than its cause.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Simulate(exampleSeed, cfg, exampleFaults(), exampleEnd, 0)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  board, lowest stamp first:\n")
	for _, e := range Board(*out) {
		b.WriteString("    " + strconv.FormatInt(e.Stamp, 10) + " " + e.Tower + ": " + e.Text + "\n")
	}
	if Correct(*out) {
		b.WriteString("  every cause sorts before its effect: yes\n")
	} else {
		b.WriteString("  every cause sorts before its effect: no\n")
	}
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
