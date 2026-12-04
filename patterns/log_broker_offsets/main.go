package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed     = 7
	exampleReadings = 6
	crashAtMs       = 108
	restartAtMs     = 178
	exampleDelayMs  = 5
)

type pattern struct{}

func exampleConfig(log bool) Config { return Config{Log: log, Readings: exampleReadings} }

// exampleFaults crash the consumer while it is working through the readings and bring it back later.
func exampleFaults() []sim.Fault { return []sim.Fault{sim.Crash(consumerNode, crashAtMs, restartAtMs)} }

// exampleScenario runs an arm of the example. Every message takes 5 ms, so the crash always lands at the same
// point of the story whatever the seed.
func exampleScenario(cfg Config) (*Outcome, *sim.World) {
	return scenarioIn(exampleSeed, cfg, sim.Options{Faults: exampleFaults(), DelayLo: exampleDelayMs, DelayHi: exampleDelayMs})
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A beehive sensor sends 6 weight readings to a broker, one every 40 ms.\n")
	b.WriteString("A consumer fetches each reading and stores it in its database, which " +
		"takes 15 ms.\n")
	b.WriteString("Each message takes 5 ms to arrive.\n")
	b.WriteString("The consumer crashes at 108 ms and is restarted at 178 ms.\n")
	b.WriteString("We list the readings in the database, and whether every reading is there.\n")
	arm(&b, "without a log (the broker hands out each reading once and forgets it)", exampleConfig(false))
	arm(&b, "with a log and offsets (the broker keeps readings; the consumer commits its place)", exampleConfig(true))
	b.WriteString("\nThe queue broker forgot a reading at the moment it handed it over.\n")
	b.WriteString("A reading that was in flight or being stored when the consumer " +
		"crashed was gone for good.\n")
	b.WriteString("The log broker kept every reading, and the consumer told it a " +
		"place only after storing.\n")
	b.WriteString("After the restart the consumer resumed from that place, and one reading " +
		"may be stored twice.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := exampleScenario(cfg)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  readings in the database, in order: " + idsText(out.Stored) + "\n")
	missing := Missing(*out, cfg.Readings)
	b.WriteString("  readings missing: " + idsText(missing) + "\n")
	b.WriteString("  readings stored more than once: " + idsText(Repeated(*out)) + "\n")
	return b.String(), w
}

func idsText(ids []int64) string {
	if len(ids) == 0 {
		return "none"
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, " ")
}

func main() { patterncli.Main(pattern{}) }
