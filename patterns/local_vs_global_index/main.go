package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed   = 7
	exampleShards = 4
)

type pattern struct{}

// examplePreload is the eight packets already on file: packet number and species.
func examplePreload() []Doc {
	species := []string{"basil", "chard", "dill", "fennel", "basil", "dill", "basil", "chard"}
	docs := make([]Doc, len(species))
	for i, s := range species {
		docs[i] = Doc{ID: int64(i + 1), Species: s}
	}
	return docs
}

// exampleOps are four lookups and three new packets, taken in turn.
func exampleOps() []Op {
	return []Op{
		{Query: "basil"},
		{Write: true, Doc: Doc{ID: 9, Species: "basil"}},
		{Query: "basil"},
		{Write: true, Doc: Doc{ID: 10, Species: "dill"}},
		{Query: "dill"},
		{Write: true, Doc: Doc{ID: 11, Species: "chard"}},
		{Query: "chard"},
	}
}

func exampleConfig(global bool) Config {
	return Config{Global: global, Shards: exampleShards, Preload: examplePreload(), Ops: exampleOps()}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A seed bank files 8 seed packets in 4 cabinets, each packet " +
		"in the cabinet its number hashes to.\n")
	b.WriteString("Staff look packets up by species, and they file new packets as they arrive.\n")
	b.WriteString("We run 4 lookups and 3 new packets, one after another, and " +
		"count the messages each kind sends.\n")
	arm(&b, "without a global index (each cabinet lists only its own packets)", exampleConfig(false))
	arm(&b, "with a global index (each species has one home cabinet that lists "+
		"all its packets)", exampleConfig(true))
	b.WriteString("\nA cabinet with a local index knows nothing about the packets in " +
		"the other cabinets.\n")
	b.WriteString("So a lookup by species goes to every cabinet, and a new " +
		"packet is filed in one.\n")
	b.WriteString("A global index answers a lookup from one cabinet.\n")
	b.WriteString("But a new packet may belong in the index of another cabinet, " +
		"so filing it can take a second message pair.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, 0)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	for _, a := range out.Answers {
		b.WriteString("  lookup " + a.Species + ": asked " + plural(a.Asked, "cabinet") + ", found " + plural(len(a.Got), "packet") + "\n")
	}
	b.WriteString("  every lookup found all the packets filed so far: " + strconv.FormatBool(Correct(*out, len(cfg.Ops))) + "\n")
	b.WriteString("  messages for the lookups: " + strconv.FormatInt(out.QueryMessages, 10) + "\n")
	b.WriteString("  messages for the new packets: " + strconv.FormatInt(out.WriteMessages, 10) + "\n")
	return b.String(), w
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

func main() { patterncli.Main(pattern{}) }
