package main

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ljammula/software-design-patterns/sim"
)

// Net is the network the example needs.
type Net interface {
	Send(from, to string, msg any)
	AddNode(name string, h sim.Handler)
}

// Clock gives each tower its own reading of the time and its own timers.
type Clock interface {
	NodeNow(node string) int64
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Config picks how a tower stamps its events: with the tower's own clock, or with a Lamport counter.
type Config struct{ Lamport bool }

// Event is one thing a tower recorded: which step of the rescue it was, who recorded it, and its stamp.
type Event struct {
	Step  int
	Tower string
	Text  string
	Stamp int64
}

// Outcome lists the events in the order they happened, which is the order of the steps. It fills in as the
// simulation runs.
type Outcome struct {
	Events []Event
}

const (
	alarmAtMs = 200 // tower-1 raises the alarm this long after the start
	reactMs   = 30  // a tower's crew takes this long to act on a message before the event is recorded
)

// steps is the rescue, one event per step: who records it and what it says. Each step is caused by the one before.
var steps = []struct{ Tower, Text string }{
	{"tower-1", "alarm raised"},
	{"tower-2", "boat sent"},
	{"tower-3", "swimmer reached"},
	{"tower-1", "alarm closed"},
}

// relay passes the rescue on to the next tower. Without logical clocks it carries only the step number.
type relay struct{ Step int }

// stampedRelay also carries the sender's Lamport counter.
type stampedRelay struct {
	Step    int
	Counter int64
}

// tower records its events and passes the rescue on.
type tower struct {
	name    string
	net     Net
	clock   Clock
	mark    Marker
	cfg     Config
	out     *Outcome
	counter int64 // the Lamport counter
}

func (t *tower) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case relay:
		t.clock.After(t.name, reactMs, func() { t.happen(m.Step) })
	case stampedRelay:
		t.counter = max(t.counter, m.Counter)
		t.clock.After(t.name, reactMs, func() { t.happen(m.Step) })
	}
}

// stamp is the number that goes on the event now: the tower's clock reading, or the next counter value.
func (t *tower) stamp() int64 {
	if !t.cfg.Lamport {
		return t.clock.NodeNow(t.name)
	}
	t.counter++
	return t.counter
}

// happen records step and, unless it is the last, sends the rescue to the next tower.
func (t *tower) happen(step int) {
	e := Event{Step: step, Tower: t.name, Text: steps[step].Text, Stamp: t.stamp()}
	t.out.Events = append(t.out.Events, e)
	t.markStep(step)
	if step == len(steps)-1 {
		return
	}
	next := steps[step+1].Tower
	if t.cfg.Lamport {
		t.net.Send(t.name, next, stampedRelay{Step: step + 1, Counter: t.counter})
		return
	}
	t.net.Send(t.name, next, relay{Step: step + 1})
}

func (t *tower) markStep(step int) {
	switch step {
	case 0:
		t.mark.Mark(t.name, "raised")
	case 1:
		t.mark.Mark(t.name, "sent")
	case 2:
		t.mark.Mark(t.name, "reached")
	case 3:
		t.mark.Mark(t.name, "closed")
	}
}

// Run registers the three towers and has tower-1 raise the alarm at 200 ms. The result fills in while the
// caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	var first *tower
	for _, name := range []string{"tower-1", "tower-2", "tower-3"} {
		t := &tower{name: name, net: net, clock: clock, mark: mark, cfg: cfg, out: out}
		net.AddNode(name, t)
		if name == "tower-1" {
			first = t
		}
	}
	clock.After("tower-1", alarmAtMs, func() { first.happen(0) })
	return out
}

// Board is the events as a display sorted by stamp would show them, lowest stamp first. Equal stamps are
// shown in tower order.
func Board(o Outcome) []Event {
	board := slices.Clone(o.Events)
	slices.SortStableFunc(board, func(a, b Event) int {
		return cmp.Or(cmp.Compare(a.Stamp, b.Stamp), strings.Compare(a.Tower, b.Tower), cmp.Compare(a.Step, b.Step))
	})
	return board
}

// Simulate runs one config in a simulated world with the given faults.
func Simulate(seed uint64, cfg Config, faults []sim.Fault, until, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults, MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(until)
	return out, w
}
