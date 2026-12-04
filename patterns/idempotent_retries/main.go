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

// exampleFaults lose the replies of two zones for a while: zone-2's for the first 100 ms, zone-3's for the first 40.
func exampleFaults() []sim.Fault {
	return []sim.Fault{
		sim.Drop("zone-2", phone, 0, 100, 1000),
		sim.Drop("zone-3", phone, 0, 40, 1000),
	}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A gardener's phone app raises the watering time of each of three " +
		"greenhouse zones by 5 minutes.\n")
	b.WriteString("The zones start at 20, 10 and 30 minutes, so they should " +
		"end at 25, 15 and 35.\n")
	b.WriteString("The app sends each request again after 60 ms with no answer, " +
		"up to 4 sends in all.\n")
	b.WriteString("Zone 2's answers are lost for the first 100 ms and zone " +
		"3's for the first 40 ms.\n")
	arm(&b, "without idempotent requests (the request says: add 5 minutes)", Config{})
	arm(&b, "with idempotent requests (the request says: set the time to the planned total)", Config{Absolute: true})
	b.WriteString("\nThe app cannot tell a lost request from a lost answer, so " +
		"it sends the same request again.\n")
	b.WriteString("A lost answer means the zone already made the change.\n")
	b.WriteString("Making a change twice is harmless only when it says where to " +
		"end up, not how far to move.\n")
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
	for _, z := range out.Zones {
		b.WriteString("  " + z.Name + ": " + strconv.FormatInt(z.Value, 10) + " minutes after " + times(z.Applied))
		if z.Value != z.Target {
			b.WriteString(": wrong, wanted " + strconv.FormatInt(z.Target, 10))
		}
		b.WriteString("\n")
	}
	b.WriteString("  zones with the planned time: " + strconv.Itoa(rightZones(out)) + " of " + strconv.Itoa(len(out.Zones)) + "\n")
	return b.String(), w
}

func times(n int) string {
	if n == 1 {
		return "1 change"
	}
	return strconv.Itoa(n) + " changes"
}

func rightZones(o *Outcome) int {
	n := 0
	for _, z := range o.Zones {
		if z.Value == z.Target {
			n++
		}
	}
	return n
}

func main() { patterncli.Main(pattern{}) }
