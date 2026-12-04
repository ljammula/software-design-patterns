package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed     = 7
	exampleRequests = 24
	exampleGapMs    = 4
	exampleService  = 10
	exampleDeadline = 80
	exampleBound    = 5
	exampleRunMs    = 1000
)

type pattern struct{}

func exampleConfig(shed bool) Config {
	gaps := make([]int64, exampleRequests)
	for i := range gaps {
		gaps[i] = exampleGapMs
	}
	return Config{Shed: shed, Bound: exampleBound, ServiceMs: exampleService, DeadlineMs: exampleDeadline, Gaps: gaps}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A ticket counter serves one customer every 10 ms.\n")
	b.WriteString("24 customers arrive, one every 4 ms. A customer who is not served within\n")
	b.WriteString("80 ms has walked away, so a late answer is no use to them.\n")
	arm(&b, "without load shedding (the counter queues every customer)", exampleConfig(false))
	arm(&b, "with load shedding (the counter turns a customer away when 5 are queued)", exampleConfig(true))
	b.WriteString("\nCustomers arrive 2.5 times faster than the counter serves them.\n")
	b.WriteString("Without a bound each arrival waits 6 ms longer than the one before,\n")
	b.WriteString("so after about the twelfth customer every answer comes after the customer has gone.\n")
	b.WriteString("With a bound of 5 the longest wait is about 50 ms plus the network.\n")
	b.WriteString("So every customer the counter accepts is served in time,\n")
	b.WriteString("and the rest hear no at once.\n")
	return b.String()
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
	b.WriteString("  served within 80 ms: " + strconv.Itoa(out.InTime) + " of " + strconv.Itoa(out.Sent) + "\n")
	b.WriteString("  served after 80 ms: " + strconv.Itoa(out.Late) + "\n")
	b.WriteString("  turned away at once: " + strconv.Itoa(out.Rejected) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
