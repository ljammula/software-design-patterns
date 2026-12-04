package main

import (
	"strconv"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/patterncli"
)

const (
	exampleSeed  = 7
	exampleRunMs = 1000
)

type pattern struct{}

// exampleConfig is a small town: 6 residents, 4 channels, all residents following channel 0 (water). Two notices
// are posted, to water and to power (channel 2); after each, three residents open their inbox.
func exampleConfig(push bool) Config {
	return Config{
		Push: push, Subscribers: 6, Channels: 4, Big: 6,
		Notices: []Notice{{At: 20, Channel: 0}, {At: 220, Channel: 2}},
		Reads: []ReadAt{
			{At: 50, Subscriber: 0}, {At: 60, Subscriber: 1}, {At: 70, Subscriber: 2},
			{At: 250, Subscriber: 3}, {At: 260, Subscriber: 4}, {At: 270, Subscriber: 5},
		},
	}
}

func (pattern) Example() string {
	var b strings.Builder
	b.WriteString("A town's alert service has 4 channels: water, roads, power and schools.\n")
	b.WriteString("6 residents each subscribe to 3 channels, and all of them subscribe to water.\n")
	b.WriteString("Two notices are posted, one to water and one to power.\n")
	b.WriteString("After each, 3 residents open their inbox, which shows the 5 newest notices.\n")
	arm(&b, "without fan-out on write (an inbox asks each subscribed channel when it is opened)", exampleConfig(false))
	arm(&b, "with fan-out on write (each notice is copied into every subscriber's inbox)", exampleConfig(true))
	b.WriteString("\nWithout copies, every inbox view asks each of its 3 channels.\n")
	b.WriteString("With copies, a view reads one list,\n")
	b.WriteString("but a notice to water is written 7 times.\n")
	b.WriteString("Which costs less depends on how often each notice is read.\n")
	b.WriteString("Here each notice is read 3 times and copied 5 times on average.\n")
	b.WriteString("So copying wins by a little, and only because the notices are read often.\n")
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
	b.WriteString("  inbox views answered correctly: " + strconv.Itoa(out.CorrectReads) + " of " + strconv.Itoa(len(cfg.Reads)) + "\n")
	b.WriteString("  store lookups per inbox view: " + strconv.FormatInt(out.Lookups/int64(max(out.Reads, 1)), 10) + "\n")
	b.WriteString("  store writes per notice: " + strconv.FormatInt(out.Writes/int64(max(out.Notices, 1)), 10) + "\n")
	b.WriteString("  store operations in all: " + strconv.FormatInt(out.Lookups+out.Writes, 10) + "\n")
	return b.String(), w
}

func main() { patterncli.Main(pattern{}) }
