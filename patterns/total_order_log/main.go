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

// exampleUpdates are six changes 15 ms apart, manager-a adding and manager-b doubling in turn.
func exampleUpdates() []Update {
	return []Update{
		{"manager-a", 0, KindAdd, 3}, {"manager-b", 15, KindDouble, 0}, {"manager-a", 30, KindAdd, 2},
		{"manager-b", 45, KindDouble, 0}, {"manager-a", 60, KindAdd, 1}, {"manager-b", 75, KindDouble, 0},
	}
}

// exampleFaults slow what reaches window-2: manager-a's messages by 100 ms when sent direct, and anything from
// the sequencer by 1 to 100 ms.
func exampleFaults() []sim.Fault {
	return []sim.Fault{
		sim.Delay("manager-a", "window-2", 0, runUntilMs, 100, 100),
		sim.Delay(sequencerName, "window-2", 0, runUntilMs, 1, 100),
	}
}

// Scenario runs one config in a simulated world with the given faults.
func Scenario(seed uint64, cfg Config, faults []sim.Fault) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A ski resort has three ticket windows, window-1 to window-3, each keeping " +
		"today's pass price. It starts at 10 coins.\n")
	b.WriteString("Two managers change it in turn, 15 ms apart: manager-a adds a " +
		"levy, 3 then 2 then 1, and manager-b doubles it, three times.\n")
	b.WriteString("Every window must apply all six changes. Messages to window-2 are slow.\n")
	b.WriteString(armBlock("without a sequencer (each window applies changes as they arrive)", false))
	b.WriteString(armBlock("with a sequencer (one numbered order, applied in number order)", true))
	b.WriteString("\nAdding then doubling is not doubling then adding, so order matters.\n")
	b.WriteString("Window-2 heard some changes later than others, and without a shared order " +
		"it applied them differently.\n")
	b.WriteString("With numbers from one sequencer, a window applies changes in number order " +
		"and holds back any that arrive early.\n")
	return b.String()
}

func armBlock(label string, sequenced bool) string {
	text, _ := armRun(label, sequenced)
	return text
}

func exampleConfig(sequenced bool) Config {
	return Config{Sequenced: sequenced, Updates: exampleUpdates()}
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, sequenced bool) (string, *sim.World) {
	out, w := Scenario(exampleSeed, exampleConfig(sequenced), exampleFaults())
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	for _, ws := range out.Windows {
		b.WriteString("  " + ws.Name + " applied " + orderOf(ws.Applied) + " and charges " + strconv.Itoa(ws.Price) + " coins\n")
	}
	b.WriteString("  all windows charge the same: " + yesNo(Correct(*out)) + "\n")
	return b.String(), w
}

func orderOf(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, " ")
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func main() { patterncli.Main(pattern{}) }
