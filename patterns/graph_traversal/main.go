package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed  = 2
	exampleNodes = 400
	exampleFan   = 4
	exampleDepth = 3
)

type pattern struct{}

func (pattern) Example() string {
	var b strings.Builder
	n := strconv.Itoa
	b.WriteString("A college lists, for each of its " + n(exampleNodes) + " courses, " + n(exampleFan) + " courses it builds on.\n")
	b.WriteString("Course " + n(exampleNodes-1) + " is the capstone. The registrar wants every course\n")
	b.WriteString("it depends on within " + n(exampleDepth) + " steps, directly or through others.\n")
	b.WriteString("The course lists are kept on a server. A message to it " +
		"and back takes 2 to 20 ms.\n")
	b.WriteString("The server spends " + n(readMs) + " ms reading one course's list from its disk.\n")
	arm(&b, armLabel(false), false)
	arm(&b, armLabel(true), true)
	b.WriteString("\nA reply names a course's direct prerequisites, and the next course to " +
		"ask about depends on it.\n")
	b.WriteString("So the client's questions go one after another, each needing a round trip.\n")
	b.WriteString("A traversal query hands the whole question to the server, next to the disk.\n")
	b.WriteString("The server reads the same lists either way, and one request keeps it busy longer.\n")
	return b.String()
}

// armLabel names an arm in the example's output and in its trace.
func armLabel(traversal bool) string {
	if traversal {
		return "with a traversal query (the server follows the references)"
	}
	return "without a traversal query (the client asks for one course at a time)"
}

func arm(b *strings.Builder, label string, traversal bool) {
	text, _ := armRun(label, traversal)
	b.WriteString(text)
}

// armRun runs one arm and returns its block of the example's output and the world it ran in.
func armRun(label string, traversal bool) (string, *sim.World) {
	w := sim.NewWorld(exampleSeed, sim.Options{})
	g := Draw(w.Stream("workload"), exampleNodes, exampleFan)
	out, err := Run(w, w, w.Log, w.Disk("server"), Config{Traversal: traversal, Graph: g, Start: exampleNodes - 1, Depth: exampleDepth})
	if err != nil {
		panic(err) // the example config is constant
	}
	w.Run(1 << 30)
	var b strings.Builder
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	b.WriteString("\n" + label + "\n")
	b.WriteString("  requests sent, each a round trip: " + n(int64(out.RoundTrips)) + "\n")
	b.WriteString("  courses found: " + n(int64(len(out.Result))) + "\n")
	b.WriteString("  virtual ms until the client has the answer: " + n(out.DoneAt) + "\n")
	b.WriteString("  course lists read by the server: " + n(int64(out.ServerReads)) + "\n")
	b.WriteString("  longest single request on the server: " + n(out.LongestMs) + " ms\n")
	b.WriteString("  answers that differed from the true set: " + n(int64(out.Wrong)) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
