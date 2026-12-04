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
	b.WriteString("A ferry company keeps its day timetable in one file on a storage server.\n")
	b.WriteString("Before it writes, an editor takes a 100 ms lease from a lock service\n")
	b.WriteString("and checks the lease still holds.\n")
	b.WriteString("editor-a gets the lease, checks it,\n")
	b.WriteString("then freezes for 300 ms before it sends its write.\n")
	b.WriteString("editor-b asks at 95 ms, gets the lease when a's has run out,\n")
	b.WriteString("and writes at once.\n")
	arm(&b, "without fencing tokens (lease only)", Config{})
	arm(&b, "with fencing tokens", Config{Fence: true})
	b.WriteString("\neditor-a's check came before its freeze,\n")
	b.WriteString("and nothing told it the lease ran out meanwhile.\n")
	b.WriteString("The lock service numbers each grant, 1 then 2,\n")
	b.WriteString("and a write carries its holder's number.\n")
	b.WriteString("The storage server remembers the highest number it has applied\n")
	b.WriteString("and refuses a lower one.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, cfg Config) {
	text, _, _ := armRun(label, cfg)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output, the world it ran in and
// whether the file ended as the newest holder wrote it.
func armRun(label string, cfg Config) (string, *sim.World, bool) {
	out, w := Scenario(exampleSeed, cfg)
	var b strings.Builder
	b.WriteString("\n" + label + "\n")
	for _, a := range out.Applied {
		b.WriteString("  applied: write from " + a.Holder + " (lease " + strconv.FormatInt(a.Token, 10) + ")\n")
	}
	b.WriteString("  refused: " + strconv.Itoa(out.Rejected) + "\n")
	last := out.Applied[len(out.Applied)-1]
	b.WriteString("  timetable file ends as " + last.Holder + " wrote it")
	ok := Correct(*out)
	if ok {
		b.WriteString(": the newest holder's\n")
	} else {
		b.WriteString(": an expired holder's\n")
	}
	return b.String(), w, ok
}

func main() { patterncli.Main(pattern{}) }
