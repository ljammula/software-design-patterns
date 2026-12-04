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
	exampleScans  = 1
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A festival checks in " + strconv.Itoa(Checkins) + " guests at the gate and hands out wristband numbers in a row.\n")
	b.WriteString("Four desks, desk-1 to desk-4, record the check-ins; the wristband number picks " +
		"the desk.\n")
	b.WriteString("Afterwards the gate asks for the records of " + strconv.Itoa(ScanWidth) + " numbers in a row.\n")
	b.WriteString(arm("without hashing (each desk holds a range of numbers)", false))
	b.WriteString(arm("with hashing (a hash of the number picks the desk)", true))
	b.WriteString("\nWith ranges, consecutive numbers share one desk, so the burst lands on it.\n")
	b.WriteString("A hash scatters neighbours over all desks, so the load spreads\n")
	b.WriteString("but the list of 100 numbers must ask every desk.\n")
	return b.String()
}

func exampleConfig(hash bool) Config {
	return Config{Seed: exampleSeed, Shards: exampleShards, Hash: hash, Pattern: KeysSequential, Scans: exampleScans}
}

func arm(label string, hash bool) string {
	text, _ := armRun(label, hash)
	return text
}

// armRun runs one arm and returns its block of the example's output and the world whose log it wrote.
func armRun(label string, hash bool) (string, *sim.World) {
	w := sim.NewWorld(exampleSeed, sim.Options{})
	cfg := exampleConfig(hash)
	out, err := Run(w.Log, w.Stream("workload"), cfg)
	if err != nil {
		panic(err) // the example config is constant
	}
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  busiest desk recorded " + strconv.Itoa(out.Busiest) + " of " + strconv.Itoa(out.Checkins) + " check-ins\n")
	b.WriteString("  the list of " + strconv.Itoa(ScanWidth) + " numbers asked " + strconv.Itoa(out.ScanRequests) + " of " + strconv.Itoa(cfg.Shards) + " desks\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
