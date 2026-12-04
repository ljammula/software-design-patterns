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

// exampleConfig has the warden write at 0, hiker-a read at 50 and hiker-b read 20 ms after hiker-a is answered.
func exampleConfig(writeBack bool) Config {
	return Config{WriteBack: writeBack, WriteAt: 0, Readers: []Reader{
		{Name: "hiker-a", At: 50},
		{Name: "hiker-b", Follows: "hiker-a", Gap: 20},
	}}
}

// exampleFaults make the first read see the new level and the second miss it by network behaviour alone:
// the warden's message reaches radio-2 and radio-3 400 to 500 ms late, hiker-a's links to radio-3 and
// hiker-b's links to radio-1 are slow.
func exampleFaults() []sim.Fault {
	return []sim.Fault{
		sim.Delay(writerName, "radio-2", 0, runUntilMs, 400, 500),
		sim.Delay(writerName, "radio-3", 0, runUntilMs, 400, 500),
		sim.Delay("hiker-a", "radio-3", 0, runUntilMs, 20, 30),
		sim.Delay("radio-3", "hiker-a", 0, runUntilMs, 20, 30),
		sim.Delay("hiker-b", "radio-1", 0, runUntilMs, 20, 30),
		sim.Delay("radio-1", "hiker-b", 0, runUntilMs, 20, 30),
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
	b.WriteString("An avalanche warning level, green (version 0), is kept on three radio " +
		"posts, radio-1 to radio-3.\n")
	b.WriteString("The warden raises it to red (version 1); a write or a " +
		"read waits for two posts.\n")
	b.WriteString("Hiker-a reads the level. Hiker-b starts to read 20 ms after hiker-a " +
		"has its answer.\n")
	b.WriteString("The warden's message reaches radio-1 at once and the other two posts " +
		"400 ms later;\n")
	b.WriteString("hiker-a's links to radio-3 are slow, and so are hiker-b's links to radio-1.\n")
	b.WriteString(armBlock("without write-back (a read returns the newest of two replies)", false))
	b.WriteString(armBlock("with write-back (a read stores what it found on two posts first)", true))
	b.WriteString("\nHiker-a's two replies included radio-1, the only post that had the write.\n")
	b.WriteString("Without write-back that red reached no other post, so hiker-b's replies were " +
		"both old.\n")
	b.WriteString("Storing red on two posts before returning means any later read meets " +
		"a post that holds it.\n")
	return b.String()
}

func armBlock(label string, writeBack bool) string {
	text, _ := armRun(label, writeBack)
	return text
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, writeBack bool) (string, *sim.World) {
	out, w := Scenario(exampleSeed, exampleConfig(writeBack), exampleFaults())
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	for _, o := range out.Ops {
		if !o.Write {
			b.WriteString("  " + readLine(o) + "\n")
		}
	}
	b.WriteString("  history can be put in one order: " + yesNo(Linearizable(out.Ops)) + "\n")
	return b.String(), w
}

func readLine(o Op) string {
	who := o.Client + " read"
	if o.Client == "hiker-b" {
		who += ", started after hiker-a had its answer"
	}
	if !o.Done {
		return who + ": no answer"
	}
	return who + ": " + LevelName(o.Value) + " (version " + strconv.Itoa(o.Value) + ")"
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func main() { patterncli.Main(pattern{}) }
