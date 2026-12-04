package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed  = 7
	exampleEndMs = 600
)

type pattern struct{}

// exampleFaults: the leader's copy of each new total reaches r2 about 200 ms late.
func exampleFaults() []sim.Fault {
	return []sim.Fault{sim.Delay(leader, follower2, 0, exampleEndMs, 200, 210)}
}

func exampleConfig(keep bool) Config {
	return Config{Targets: [refreshes]string{leader, follower2, follower3}, AtMs: [refreshes]int64{40, 80, 120}, Keep: keep}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A ski hill's snow total is on three copies: the leader, r2 and r3.\n")
	b.WriteString("A weather station posts a new total, 31 cm (version 2), " +
		"replacing 24 cm (version 1).\n")
	b.WriteString("The leader copies each total to r2 about 200 ms later.\n")
	b.WriteString("A skier refreshes the page at 40, 80 and 120 ms.\n")
	b.WriteString("The balancer sends the refreshes to the leader, r2 and r3 in turn.\n")
	arm(&b, "without remembering the highest version", exampleConfig(false))
	arm(&b, "with the highest version remembered", exampleConfig(true))
	b.WriteString("\nEvery refresh happened after the station posted the total.\n")
	b.WriteString("Without a memory, each refresh depends only on the copy that answers it.\n")
	b.WriteString("With one, the skier shows a version only if " +
		"it is not lower than one already shown.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _ := armRun(label, cfg)
	b.WriteString(text)
}

func reading(i int, r Reading) string {
	names := [refreshes]string{"first", "second", "third"}
	var b strings.Builder
	for _, from := range r.Skipped {
		b.WriteString("  " + from + " answered below the version already shown, so it was skipped\n")
	}
	if !r.Done {
		return b.String() + "  " + names[i] + " refresh: no answer\n"
	}
	b.WriteString("  " + names[i] + " refresh showed " + r.Value + " (version " + strconv.FormatInt(r.Version, 10) + ") from " + r.From + "\n")
	return b.String()
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, cfg Config) (string, *sim.World) {
	out, w := Scenario(exampleSeed, cfg, exampleFaults(), exampleEndMs)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	for i, r := range out.Readings {
		b.WriteString(reading(i, r))
	}
	b.WriteString("  versions shown never went down: " + strconv.FormatBool(Correct(*out)) + "\n")
	b.WriteString("  messages sent: " + strconv.FormatInt(w.Metrics.Get("messages"), 10) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
