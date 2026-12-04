package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const exampleSeed = 3

type pattern struct{}

// exampleSteps is a day in the middle of the rollout: four cards, written, read and updated by
// different releases of the card service.
func exampleSteps(cards []Card) []Step {
	return []Step{
		{Card: cards[0], Writer: 2, Reader: 1},
		{Card: cards[1], Writer: 1, Reader: 2},
		{Card: cards[2], Writer: 2, Reader: 2, Updater: 1},
		{Card: cards[3], Writer: 1, Reader: 1},
	}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A swimming club stores membership cards: an id, a name and a postcode.\n")
	b.WriteString("Release 2 of the card service adds a phone number between the name " +
		"and the postcode.\n")
	b.WriteString("During the rollout both releases run at once. Four cards pass through:\n")
	b.WriteString("card 0 is written by release 2 and read by release 1,\n")
	b.WriteString("card 1 is written by release 1 and read by release 2,\n")
	b.WriteString("card 2 is written by release 2, then release 1 changes its postcode, " +
		"then release 2 reads it,\n")
	b.WriteString("and card 3 is written and read by release 1.\n")
	b.WriteString("Each reader checks every field its release knows against the true card.\n")
	arm(&b, "without field tags (fields stored by position)", false)
	arm(&b, "with field tags (tag, length and value; unknown fields kept)", true)
	b.WriteString("\nBy position, release 1 takes the next bytes to be the postcode, and " +
		"the phone number is what it finds there.\n")
	b.WriteString("Release 2 cannot decode card 1: it was written before " +
		"the phone field, so its bytes run out.\n")
	b.WriteString("Release 2 cannot decode card 2 either: release 1 rewrote it in its own layout,\n")
	b.WriteString("with no phone field, so release 2 takes the postcode " +
		"for the phone number and finds no postcode.\n")
	b.WriteString("With tags, each field is found by its tag, a missing field takes its default,\n")
	b.WriteString("and release 1 hands the phone number back unread when it rewrites the card.\n")
	return b.String()
}

func arm(b *strings.Builder, label string, tagged bool) {
	text, _ := armRun(label, tagged)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, tagged bool) (string, *sim.World) {
	w := sim.NewWorld(exampleSeed, sim.Options{})
	cfg := Config{Tagged: tagged, Latest: releaseNew, Steps: exampleSteps(DrawCards(w.Stream("workload"), 4))}
	out, err := Run(w.Disk("store"), w.Log, cfg)
	if err != nil {
		panic(err) // the example config is constant
	}
	var b strings.Builder
	n := strconv.Itoa
	b.WriteString("\n" + label + "\n")
	b.WriteString("  fields read correctly: " + n(out.Checked-out.Wrong) + " of " + n(out.Checked) + "\n")
	b.WriteString("  cards a release could not decode: " + n(out.Errors) + "\n")
	for _, p := range out.Problems {
		b.WriteString("  card " + n(p.Card) + ": " + describe(p) + "\n")
	}
	return b.String(), w
}

func describe(p Problem) string {
	if p.Err != "" {
		return "release " + n1(p.Release) + " could not decode it"
	}
	return "release " + n1(p.Release) + " read " + p.Field + " as \"" + p.Got + "\", true value \"" + p.Want + "\""
}

func n1(v int) string { return strconv.Itoa(v) }

func main() { patterncli.Main(pattern{}) }
