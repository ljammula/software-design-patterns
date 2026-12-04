package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("Flag dark-mode is off (version 1) on three replicas, r1 r2 r3.\n")
	b.WriteString("A writer turns it on (version 2); later a reader asks.\n")
	b.WriteString("r3 receives the write late, the reader cannot reach r1,\n")
	b.WriteString("and the link from r2 to the reader is slow.\n")
	arm(&b, "without quorums", Config{N: 3, W: 1, R: 1})
	arm(&b, "with quorums", Config{N: 3, W: 2, R: 2})
	b.WriteString("\nThe slow r2 link is why the first reply comes from lagging r3.\n")
	b.WriteString("W + R = 4 is above N = 3.\n")
	b.WriteString("So every read set meets the write set.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg)
	var b strings.Builder
	b.WriteString("\n" + label + " (N=" + strconv.Itoa(cfg.N) + " W=" + strconv.Itoa(cfg.W) + " R=" + strconv.Itoa(cfg.R) + ")\n")
	b.WriteString("  write acknowledged: " + strconv.FormatBool(out.WriteAcked) + "\n")
	if !out.ReadDone {
		b.WriteString("  read: unavailable\n")
		return b.String(), w
	}
	b.WriteString("  read returned dark-mode=" + out.Value + " (version " + strconv.FormatInt(out.Version, 10) + ")")
	if out.Version == 2 {
		b.WriteString(": fresh\n")
	} else {
		b.WriteString(": stale\n")
	}
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
