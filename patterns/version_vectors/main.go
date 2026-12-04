package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed  = 7
	exampleEndMs = 500
)

type pattern struct{}

// exampleFaults: the link between the copies is cut until 150 ms, and r1's clock reads 250 ms ahead.
func exampleFaults() []sim.Fault {
	return []sim.Fault{sim.Partition(copy1, copy2, 0, 150), sim.Skew(copy1, 250)}
}

func exampleConfig(vectors bool) Config { return Config{VersionVectors: vectors, CousinAtMs: 100} }

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A wedding guest list keeps one meal choice for Rosa " +
		"on two copies, r1 and r2.\n")
	b.WriteString("At 0 ms Aunt Mae sets it to fish on r1.\n")
	b.WriteString("At 100 ms Cousin Ben sets it to veg on r2.\n")
	b.WriteString("The copies swap what they hold every 50 ms.\n")
	b.WriteString("The link between them is cut until 150 ms, " +
		"and r1's clock runs 250 ms ahead.\n")
	arm(&b, "without version vectors (the later clock stamp wins)", exampleConfig(false))
	arm(&b, "with version vectors", exampleConfig(true))
	b.WriteString("\nBen's edit was made while r2 had not heard of Mae's, " +
		"and Mae's was not made after his.\n")
	b.WriteString("A clock stamp cannot say that, so one edit replaced the other without a word.\n")
	b.WriteString("A version vector shows that neither edit had seen the other, and keeps both.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

func held(values []string) string {
	if len(values) == 0 {
		return "nothing"
	}
	return strings.Join(values, ", ")
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleFaults(), exampleEndMs)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  both edits acknowledged: " + strconv.FormatBool(out.AuntAcked && out.CousinAcked) + "\n")
	b.WriteString("  r1 holds: " + held(out.Final[0]) + "\n")
	b.WriteString("  r2 holds: " + held(out.Final[1]) + "\n")
	b.WriteString("  a conflict was reported: " + strconv.FormatBool(out.Conflict()) + "\n")
	b.WriteString("  no acknowledged edit lost without a report: " + strconv.FormatBool(Correct(*out)) + "\n")
	b.WriteString("  bytes sent: " + strconv.FormatInt(w.Metrics.Get("bytes_sent"), 10) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
