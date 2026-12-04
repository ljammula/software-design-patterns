package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed       = 7
	exampleReads      = 12
	exampleGapMs      = 20
	exampleScaleAtMs  = 20
	exampleScanShare  = 250 // per thousand
	exampleInitial    = 4
	exampleAdded      = 2
	exampleCollection = 48
	exampleRunMs      = 1000
)

type pattern struct{}

func exampleConfig(shared bool) Config {
	return Config{
		Shared: shared, Initial: exampleInitial, Added: exampleAdded, Collections: exampleCollection,
		ScaleAtMs: exampleScaleAtMs,
		Reads:     drawReads(exampleSeed, exampleReads, exampleScaleAtMs, exampleGapMs, exampleScanShare, exampleCollection),
	}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A sound archive holds 48 collections of 100 MB, spread over 4 analysis machines.\n")
	b.WriteString("At 20 ms two more machines are added. Twelve reads follow, one every 20 ms.\n")
	b.WriteString(scanLine(exampleConfig(false)))
	arm(&b, "without shared storage (each collection lives on one machine's own disk)", exampleConfig(false))
	arm(&b, "with shared storage (every collection lives in one store that all machines read)", exampleConfig(true))
	b.WriteString("\nA machine can answer only for collections on its own disk.\n")
	b.WriteString("So the new machines had to be sent their share before they could answer.\n")
	b.WriteString("With shared storage every machine reaches every collection.\n")
	b.WriteString("So the new ones only need to start.\n")
	b.WriteString("The price is that each read now crosses the network to the store.\n")
	return b.String()
}

// scanLine says how many of the run's reads scan a whole collection; the rest look up one small record.
func scanLine(cfg Config) string {
	scans := 0
	for _, r := range cfg.Reads {
		if r.Scan {
			scans++
		}
	}
	return "Reads that scan a whole collection: " + strconv.Itoa(scans) + " of " + strconv.Itoa(len(cfg.Reads)) +
		". The rest look up one small record.\n"
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleRunMs, 0)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  data copied between machines: " + strconv.FormatInt(out.BytesMovedMB, 10) + " MB\n")
	b.WriteString("  new machines ready to answer for their share: " + strconv.FormatInt(out.ReadyMs, 10) + " ms after they were added\n")
	b.WriteString("  mean time to answer a read: " + strconv.FormatInt(out.TotalReadMs/int64(max(out.Answered, 1)), 10) + " ms\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
