package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed = 7
	runUntilMs  = 1000
)

type pattern struct{}

// exampleConfig is the run the example prints: row 2 moves at 100 ms, the app reads every 60 ms and
// refreshes its map at 280 ms, and the warden books pitch 5 at 150 ms.
func exampleConfig(check bool) Config {
	return Config{Check: check, Move: true, MoveAt: 100, Reads: 6, ReadFirst: 20, ReadEvery: 60, RefreshEvery: 280, WriteAt: 150}
}

// Scenario runs one config in a fresh world and returns what it came to and the world.
func Scenario(seed uint64, cfg Config, faults []sim.Fault) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A campsite has nine pitches in three rows. Hut-1, hut-2 and hut-3 " +
		"each look after one row.\n")
	b.WriteString("The booking app caches a map of which hut holds which row " +
		"and asks hut-2 about pitch 5, every 60 ms.\n")
	b.WriteString("At 100 ms the placement service hands row 2 (pitches 4 to " +
		"6) to hut-3.\n")
	b.WriteString("At 150 ms the warden books pitch 5. The app refreshes its " +
		"map once, at 280 ms.\n")
	b.WriteString(armBlock("without an ownership check", false))
	b.WriteString(armBlock("with an ownership check and redirect", true))
	b.WriteString("\nA hut that keeps its old copy answers whatever it is asked.\n")
	b.WriteString("A hut that checks the map version refuses, and its reply carries " +
		"the newer map.\n")
	b.WriteString("The app learns the new owner from that reply, not from its " +
		"next refresh.\n")
	return b.String()
}

func armBlock(label string, check bool) string {
	text, _ := armRun(label, check)
	return text
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, check bool) (string, *sim.World) {
	out, w := Scenario(exampleSeed, exampleConfig(check), nil)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  reads answered by a hut that no longer held the " +
		"row: " + strconv.Itoa(NonOwnerAnswers(*out)) + " of " + strconv.Itoa(out.Attempted) + "\n")
	b.WriteString("  reads of pitch 5 that still said free after the " +
		"booking: " + strconv.Itoa(StaleReads(*out)) + "\n")
	b.WriteString("  redirects followed by the app: " + strconv.Itoa(out.Redirects) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
