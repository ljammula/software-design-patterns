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

// exampleFaults: the leader's copy of each change reaches r2 about 250 ms late.
func exampleFaults() []sim.Fault {
	return []sim.Fault{sim.Delay(leader, follower2, 0, exampleEndMs, 250, 260)}
}

func exampleConfig(check bool) Config {
	return Config{ReadFrom: follower2, ReadAtMs: 40, CheckOwnWrite: check}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A school keeps each child's bus pickup stop " +
		"on three copies: the leader, r2 and r3.\n")
	b.WriteString("A parent changes the stop from Elm St (version 1) to Oak St, " +
		"and the leader confirms at once.\n")
	b.WriteString("The leader copies each change to r2 about 250 ms later.\n")
	b.WriteString("40 ms after the change, the parent reloads the page, " +
		"and the load balancer sends the read to r2.\n")
	arm(&b, "without a check on the parent's own change", exampleConfig(false))
	arm(&b, "with a check on the parent's own change", exampleConfig(true))
	b.WriteString("\nThe leader confirmed version 2 before the page was reloaded.\n")
	b.WriteString("Without the check, r2 answered from a copy that had not received it yet.\n")
	b.WriteString("With it, the parent sees the version it was given " +
		"and asks the leader when a copy is behind.\n")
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
	b.WriteString("  change confirmed: " + strconv.FormatBool(out.WriteAcked) + " (version " + strconv.FormatInt(out.WrittenVersion, 10) + ")\n")
	if out.Redirected {
		b.WriteString("  r2 answered with an older version, so the read went to the leader\n")
	}
	if !out.ReadDone {
		b.WriteString("  reload: no answer\n")
		return b.String(), w
	}
	b.WriteString("  reload answered by " + out.AnsweredBy + " with " + out.Value + " (version " + strconv.FormatInt(out.Version, 10) + ")")
	if out.Version >= out.WrittenVersion {
		b.WriteString(": fresh\n")
	} else {
		b.WriteString(": stale\n")
	}
	b.WriteString("  messages sent: " + strconv.FormatInt(w.Metrics.Get("messages"), 10) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
