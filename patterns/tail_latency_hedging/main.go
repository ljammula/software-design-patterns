package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed  = 7
	exampleK     = 5
	exampleLabel = "5 lookups"
)

type pattern struct{}

func exampleConfig(hedge bool) Config {
	return Config{Seed: exampleSeed, K: exampleK, Requests: 1, Stalled: []int64{2}, Hedge: hedge}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A trip planner builds one page by asking " + exampleLabel + " at once.\n")
	b.WriteString("Two timetable servers, replica-a and replica-b, can each answer any lookup.\n")
	b.WriteString("The page is ready when every lookup has an answer.\n")
	b.WriteString("Lookup 3 happens to land on a server that is stalling.\n")
	arm(&b, "without hedging", exampleConfig(false))
	arm(&b, "with hedging (second copy once a lookup has waited over "+strconv.FormatInt(UsualP95Ms(), 10)+" ms, the usual p95)", exampleConfig(true))
	b.WriteString("\nThe page waits for its slowest lookup.\n")
	b.WriteString("Hedging sent the stalled lookup's second copy to the other server,\n")
	b.WriteString("which was not stalling, and the first reply won.\n")
	b.WriteString("The price is the extra calls.\n")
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
	if len(out.LatenciesMs) == 0 {
		b.WriteString("  page never ready\n")
	} else {
		b.WriteString("  page ready after " + strconv.FormatInt(out.LatenciesMs[0], 10) + " ms\n")
	}
	b.WriteString("  backend calls: " + strconv.FormatInt(out.Calls, 10) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
