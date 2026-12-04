package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 7

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("Five nodes, n1 to n5, keep one log of values. Client-a wants to store red\n")
	b.WriteString("and client-b wants to store blue. Each sends its value to every node,\n")
	b.WriteString("and asks again every 100 ms until a leader says it is committed.\n")
	b.WriteString("From 500 ms to 1300 ms the network splits\n")
	b.WriteString("n1 and n2 from n3, n4 and n5.\n")
	b.WriteString("Client-a can reach only n1 and n2, client-b only n3, n4 and n5.\n")
	arm(&b, "without terms and votes (a node that hears no leader names itself leader)", Config{})
	arm(&b, "with terms and majority votes (Raft-style election and replication)", Config{Consensus: true})
	b.WriteString("\nWhen the split began, n3, n4 and n5 heard no leader and timed out.\n")
	b.WriteString("Without votes, n3 named itself leader, so each side had a leader\n")
	b.WriteString("that committed once everyone it could hear had stored the value.\n")
	b.WriteString("With votes, only the side of three could win, and only a leader\n")
	b.WriteString("with a majority could commit. The side of two could not commit,\n")
	b.WriteString("and when the network healed its entry was replaced.\n")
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
	b.WriteString("\n" + label + "\n")
	for _, want := range clientWants {
		lines := commitLines(out.Commits, want)
		if len(lines) == 0 {
			lines = []string{"  " + want + ": never committed\n"}
		}
		b.WriteString(strings.Join(lines, ""))
	}
	if slot := conflictSlot(*out); slot != 0 {
		b.WriteString("  two different values at one slot: yes, slot " + strconv.FormatInt(slot, 10) + "\n")
	} else {
		b.WriteString("  two different values at one slot: no\n")
	}
	return b.String(), w
}

// commitLines is one line for each distinct slot and committing leader a value was committed by; a leader
// that loses the role and wins it again commits the same slot twice, and is listed once.
func commitLines(commits []Commit, value string) []string {
	var lines []string
	for _, c := range commits {
		line := "  " + value + ": committed at slot " + strconv.FormatInt(c.Slot, 10) + " by " + c.By + "\n"
		if c.Value == value && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return lines
}

func main() { patterncli.Main(pattern{}) }
