package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed  = 7
	exampleNodes = 4
	exampleVNode = 16
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A map-tile cache has " + strconv.Itoa(exampleNodes) + " servers, cache-1 to cache-" + strconv.Itoa(exampleNodes) + ", holding " + strconv.Itoa(KeyCount) + " tiles.\n")
	b.WriteString("A fifth server, cache-5, joins. Each tile is found by hashing its name.\n")
	b.WriteString("We count the tiles whose server changes,\n")
	b.WriteString("and how evenly the five servers share the tiles.\n")
	arm(&b, "without a ring (hash mod N)", Config{Seed: exampleSeed, Nodes: exampleNodes, Keys: KeyCount})
	arm(&b, "with a hash ring ("+strconv.Itoa(exampleVNode)+" points per server)", Config{Seed: exampleSeed, Nodes: exampleNodes, Keys: KeyCount, Ring: true, VNodes: exampleVNode})
	b.WriteString("\nOn the ring, the new server takes tiles\n")
	b.WriteString("only from the stretches of the circle it sits on.\n")
	b.WriteString("With mod N, the remainder of most tiles changes\n")
	b.WriteString("when the divisor goes from 4 to 5.\n")
	b.WriteString("A fifth of the tiles is the fair share for the new server.\n")
	b.WriteString("The ring is less even here: more points per server would narrow it.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world whose log it wrote.
func armRun(label string, cfg Config) (string, *sim.World) {
	w := sim.NewWorld(cfg.Seed, sim.Options{})
	out, err := Run(w.Log, cfg)
	if err != nil {
		panic(err) // the example configs are constants
	}
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  tiles that changed server: " + strconv.Itoa(out.Moved) + " of " + strconv.Itoa(cfg.Keys) + "\n")
	b.WriteString("  busiest server holds " + strconv.Itoa(out.MaxLoadPerThousand) + " per thousand of an even share\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
