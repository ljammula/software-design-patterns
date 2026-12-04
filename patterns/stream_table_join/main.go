package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

// exampleExits are six cars leaving, 40 ms apart.
func exampleExits() []Exit {
	return []Exit{
		{At: 30, Lot: 0, Hours: 2}, {At: 70, Lot: 1, Hours: 1}, {At: 110, Lot: 1, Hours: 3},
		{At: 150, Lot: 2, Hours: 1}, {At: 190, Lot: 1, Hours: 2}, {At: 230, Lot: 0, Hours: 1},
	}
}

// exampleChanges raise lot B's rate from 6 to 9 between the second and third exit.
func exampleChanges() []RateChange { return []RateChange{{At: 90, Lot: 1, Rate: 9}} }

func exampleConfig(stream bool) Config {
	return Config{Stream: stream, Exits: exampleExits(), Changes: exampleChanges()}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A car park company bills each car when it leaves, hours times " +
		"the lot's hourly rate.\n")
	b.WriteString("Lots A, B and C charge 4, 6 and 3 an hour. " +
		"A billing service reads the rate table at 0 ms.\n")
	b.WriteString("Six cars leave, 40 ms apart from 30 ms. At 90 ms, " +
		"lot B's rate changes to 9.\n")
	b.WriteString("We list each bill, and how many were charged at a rate " +
		"that was out of date.\n")
	arm(&b, "without a table stream (the rates are read once, at the start)", exampleConfig(false))
	arm(&b, "with a table stream (the service keeps its copy of the rates current)", exampleConfig(true))
	b.WriteString("\nThe rate change happened in the table, not in the billing service's copy.\n")
	b.WriteString("Nothing told the service about it, so it kept billing lot B " +
		"at the rate it had read.\n")
	b.WriteString("The table's change stream carried each new rate to the service as it happened.\n")
	b.WriteString("Every exit after 90 ms in lot B was billed at 9.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, sim.Options{})
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	for _, bill := range out.Bills {
		e := cfg.Exits[bill.Exit]
		b.WriteString("  " + n(e.At) + " ms lot " + LotNames[e.Lot] + ", " + n(e.Hours) + " h: bill " + n(bill.Amount) + "\n")
	}
	b.WriteString("  bills charged at an out-of-date rate: " + n(int64(len(OutOfDate(cfg, *out)))) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
