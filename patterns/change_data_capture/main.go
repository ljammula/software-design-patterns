package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

// exampleUpdates are two price changes for the same pass, 5 ms apart.
func exampleUpdates() []Update { return []Update{{At: 0, Price: 15}, {At: 5, Price: 14}} }

func exampleConfig(log bool) Config { return Config{Log: log, Updates: exampleUpdates()} }

// exampleOptions fix every message delay: clerk 1's write reaches the database late and the cache early, and
// clerk 2's the other way round. Every other message takes 5 ms.
func exampleOptions() sim.Options {
	return sim.Options{DelayLo: 5, DelayHi: 5, Faults: []sim.Fault{
		sim.Delay("clerk1", dbNode, 0, runUntilMs, 20, 20),
		sim.Delay("clerk1", cacheNode, 0, runUntilMs, 5, 5),
		sim.Delay("clerk2", dbNode, 0, runUntilMs, 2, 2),
		sim.Delay("clerk2", cacheNode, 0, runUntilMs, 15, 15),
	}}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A climbing gym keeps the price of a day pass in a " +
		"database, and a cache serves it to the entrance tills.\n")
	b.WriteString("Both start at 12. Clerk 1 sets the price to 15 at " +
		"0 ms; clerk 2 sets it to 14 at 5 ms.\n")
	b.WriteString("Clerk 1's write takes 20 ms to reach the database and 5 " +
		"ms to reach the cache.\n")
	b.WriteString("Clerk 2's write takes 2 ms to reach the database and 15 " +
		"ms to reach the cache.\n")
	b.WriteString("At 400 ms we compare the two prices.\n")
	arm(&b, "without a change log (each clerk writes the database and the cache)", exampleConfig(false))
	arm(&b, "with a change log (clerks write the database; the cache reads its log)", exampleConfig(true))
	b.WriteString("\nThe database took clerk 2's write first and clerk 1's last, so " +
		"it ended on 15.\n")
	b.WriteString("The cache took them in the opposite order and ended on 14, " +
		"and nothing ever corrects it.\n")
	b.WriteString("The database's log records its own order of changes, 14 and then 15.\n")
	b.WriteString("The cache applied that log in order, so it ended where the database did.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleOptions())
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  price in the database: " + n(out.DBValue) + "\n")
	b.WriteString("  price in the cache: " + n(out.CacheValue) + "\n")
	b.WriteString("  cache agrees with the database: " + strconv.FormatBool(out.Agrees()) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
