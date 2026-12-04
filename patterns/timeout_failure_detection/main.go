package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

var exampleScenario = Scenario{Seed: exampleSeed, SpreadMs: 200, DiedAtMs: 3000, RunUntilMs: 6000}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A radio taxi sends a still-here message to its dispatcher every 100 ms.\n")
	b.WriteString("The dispatcher suspects the taxi when the next message is late.\n")
	b.WriteString("The taxi is on the road until 3000 ms, then its radio dies.\n")
	b.WriteString("Each message takes 20 to 220 ms to arrive.\n")
	arm(&b, "without adaptation (fixed timeout 150 ms)", Config{FixedMs: 150})
	arm(&b, "with adaptation (mean gap plus 4 mean deviations of the last 20 gaps)", Config{Adaptive: true})
	b.WriteString("\nTwo delays differ by up to 200 ms, so a gap between " +
		"arrivals can reach 300 ms.\n")
	b.WriteString("A fixed 150 ms timeout fires on those gaps while the taxi is fine.\n")
	b.WriteString("The adaptive timeout grows with the gaps it has seen,\n")
	b.WriteString("so it stayed quiet here, and it took longer to notice the dead radio.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Simulate(exampleScenario, cfg, 0)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  false suspicions while the taxi was alive: " + strconv.FormatInt(FalseSuspicions(*out, exampleScenario.DiedAtMs), 10) + "\n")
	b.WriteString("  suspicions taken back: " + strconv.Itoa(out.Recants) + "\n")
	after, ok := DetectedAfter(*out, exampleScenario.DiedAtMs)
	if !ok {
		b.WriteString("  dead radio: never suspected\n")
		return b.String(), w
	}
	b.WriteString("  dead radio suspected " + strconv.FormatInt(after, 10) + " ms after it died\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
