package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed  = 7
	exampleEndMs = 450
)

type pattern struct{}

// exampleFaults: r2 is cut off from r1 and r3 from 100 ms to 220 ms.
func exampleFaults() []sim.Fault {
	return []sim.Fault{
		sim.Partition("r2", "r1", 100, 220),
		sim.Partition("r2", "r3", 100, 220),
	}
}

func exampleConfig(perPoint bool) Config {
	return Config{
		Incs: []Inc{
			{At: 60, Point: 0, Tins: 4},
			{At: 110, Point: 1, Tins: 3},
			{At: 160, Point: 2, Tins: 5},
			{At: 210, Point: 1, Tins: 2},
		},
		GossipEveryMs: 50, GossipUntilMs: 350, ReportAtMs: 400, PerPoint: perPoint,
	}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A food bank counts tins handed in at three drop-off points, r1, r2 and r3.\n")
	b.WriteString("Each point passes what it knows to the next one " +
		"round a ring every 50 ms.\n")
	b.WriteString("Tins are handed in: 4 at r1, 3 at r2, " +
		"5 at r3, 2 at r2, so 14 in all.\n")
	b.WriteString("r2 is cut off from the other two between 100 and 220 ms.\n")
	arm(&b, "without a count per point (one number, the larger kept)", exampleConfig(false))
	arm(&b, "with a count per point, merged entry by entry", exampleConfig(true))
	b.WriteString("\nA point that hears a larger number cannot tell " +
		"whether it already includes its own tins.\n")
	b.WriteString("Taking the larger number drops the tins counted only on the other side.\n")
	b.WriteString("Keeping one count per point and taking the larger " +
		"of each loses none, in any order.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleFaults(), exampleEndMs)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  tins handed in: " + strconv.FormatInt(out.HandedIn, 10) + "\n")
	for i, name := range points {
		b.WriteString("  " + name + " reports: " + strconv.FormatInt(out.Reports[i], 10) + "\n")
	}
	b.WriteString("  every point reports the total handed in: " + strconv.FormatBool(Correct(*out)) + "\n")
	b.WriteString("  messages sent: " + strconv.FormatInt(w.Metrics.Get("messages"), 10) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
