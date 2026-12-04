package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed  = 7
	pollMs       = 40
	auditMs      = 360
	exampleRunMs = 400
	exampleDelay = 5
	crashAtMs    = 83
	restartAtMs  = 140
)

type pattern struct{}

func exampleConfig(derive bool) Config {
	return Config{Derive: derive, PollMs: pollMs, AuditMs: auditMs, FixedDelayMs: exampleDelay, Edits: []Edit{
		{At: 20, Key: "i1", Title: "Blue Umbrella"},
		{At: 70, Key: "i2", Title: "Red Scarf"},
		{At: 120, Key: "i3", Title: "House Keys"},
		{At: 170, Key: "i1", Title: "Blue Golf Umbrella"},
		{At: 220, Key: "i4", Title: "Reading Glasses"},
		{At: 270, Key: "i4", Title: "Glasses In Case"},
	}}
}

// exampleFaults crash the app part-way through the run and bring it back later.
func exampleFaults() []sim.Fault { return []sim.Fault{sim.Crash(appNode, crashAtMs, restartAtMs)} }

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A lost-property office logs each found item in a database.\n")
	b.WriteString("A search index holds each item's description in lower case.\n")
	b.WriteString("Six edits arrive, one every 50 ms from 20 ms. The app that applies them\n")
	b.WriteString("crashes at 83 ms and is restarted at 140 ms. Every message takes 5 ms.\n")
	b.WriteString("At 360 ms the index is compared with the database.\n")
	arm(&b, "without a change log (the app writes the database, then the search index)", exampleConfig(false))
	arm(&b, "with a change log (the search index is built from the database's log)", exampleConfig(true))
	b.WriteString("\nIn both runs the app stored i2, then crashed before the database's reply arrived.\n")
	b.WriteString("Without a log, nothing remembers that the index write was owed.\n")
	b.WriteString("So i2 stays out of search.\n")
	b.WriteString("With a log, the app never writes the index.\n")
	b.WriteString("The index reads each change from the log, in order, and keeps its place.\n")
	b.WriteString("So the lost reply costs nothing: the change is in the log.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleFaults(), exampleRunMs, 0)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	b.WriteString("  edits confirmed to the editor: " + strconv.Itoa(out.Acked) + " of " + strconv.Itoa(len(cfg.Edits)) + "\n")
	b.WriteString("  database holds " + strconv.Itoa(len(out.Record)) + " items: " + strings.Join(sim.SortedKeys(out.Record), " ") + "\n")
	b.WriteString("  search index holds " + strconv.Itoa(len(out.Index)) + " entries: " + strings.Join(sim.SortedKeys(out.Index), " ") + "\n")
	if out.Consistent() {
		b.WriteString("  index matches the database: yes\n")
	} else {
		b.WriteString("  index matches the database: no\n")
	}
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
