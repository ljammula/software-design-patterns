package main

import (
	"slices"

	"github.com/ljammula/software-design-patterns/sim"
)

// Net is the network the example needs.
type Net interface {
	Send(from, to string, msg any)
	AddNode(name string, h sim.Handler)
}

// Clock is the timer source the example needs.
type Clock interface {
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// The drop-off points pass their state round a ring: r1 to r2, r2 to r3, r3 to r1.
var points = [3]string{"r1", "r2", "r3"}

// Inc is one batch of tins handed in at a drop-off point (an index into points) at a time.
type Inc struct {
	At    int64
	Point int
	Tins  int64
}

// Config lists the batches, how often and for how long the points pass their state on, when each point reports,
// and whether a point keeps one count per point (a grow-only counter) or one number.
type Config struct {
	Incs          []Inc
	GossipEveryMs int64
	GossipUntilMs int64
	ReportAtMs    int64
	PerPoint      bool
}

// Outcome is what the points held. It fills in as the simulation runs.
type Outcome struct {
	HandedIn int64
	Applied  int64 // batches a point accepted, counted as they are applied
	Reports  [3]int64
	Settled  bool
}

// counter is how a drop-off point keeps the total.
type counter interface {
	add(tins int64)
	state() any
	merge(remote any) bool
	total() int64
}

// oneNumber keeps one number and, when it hears another point's number, keeps the larger.
type oneNumber struct{ n int64 }

func (c *oneNumber) add(tins int64) { c.n += tins }

func (c *oneNumber) state() any { return c.n }

func (c *oneNumber) merge(remote any) bool {
	r := remote.(int64)
	if r <= c.n {
		return false
	}
	c.n = r
	return true
}

func (c *oneNumber) total() int64 { return c.n }

// Counts holds how many tins each point has taken in, by that point's own count.
type Counts [3]int64

// perPoint keeps one count per drop-off point. A point changes only its own entry, and merging takes the larger
// entry for each point, so merging in any order, or twice, gives the same result.
type perPoint struct {
	self   int
	counts Counts
}

func (c *perPoint) add(tins int64) { c.counts[c.self] += tins }

func (c *perPoint) state() any { return c.counts }

func (c *perPoint) merge(remote any) bool {
	r := remote.(Counts)
	changed := false
	for i := range c.counts {
		if r[i] > c.counts[i] {
			c.counts[i], changed = r[i], true
		}
	}
	return changed
}

func (c *perPoint) total() int64 {
	sum := int64(0)
	for _, n := range c.counts {
		sum += n
	}
	return sum
}

type gossip struct{ State any }

// point is one drop-off point. It adds tins handed in, passes its state to the next point in the ring every
// cfg.GossipEveryMs, and merges the state it receives.
type point struct {
	name  string
	next  string
	net   Net
	clock Clock
	mark  Marker
	cfg   Config
	c     counter
	out   *Outcome
}

func (p *point) Receive(_ string, msg any) {
	if m, ok := msg.(gossip); ok && p.c.merge(m.State) {
		p.mark.Mark(p.name, "merge")
	}
}

func (p *point) handIn(tins int64) func() {
	return func() {
		p.mark.Mark(p.name, "add")
		p.c.add(tins)
		p.out.Applied++
	}
}

func (p *point) tick(at int64) {
	p.net.Send(p.name, p.next, gossip{State: p.c.state()})
	if at+p.cfg.GossipEveryMs <= p.cfg.GossipUntilMs {
		p.clock.After(p.name, p.cfg.GossipEveryMs, func() { p.tick(at + p.cfg.GossipEveryMs) })
	}
}

func newCounter(cfg Config, self int) counter {
	if cfg.PerPoint {
		return &perPoint{self: self}
	}
	return &oneNumber{}
}

// Run registers the three points, schedules the batches, the state passing and the final report. The result fills
// in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	for _, in := range cfg.Incs {
		out.HandedIn += in.Tins
	}
	pts := make([]*point, len(points))
	for i, name := range points {
		pts[i] = &point{name: name, next: points[(i+1)%len(points)], net: net, clock: clock, mark: mark, cfg: cfg, c: newCounter(cfg, i), out: out}
		net.AddNode(name, pts[i])
		clock.After(name, cfg.GossipEveryMs, func() { pts[i].tick(cfg.GossipEveryMs) })
		clock.After(name, cfg.ReportAtMs, func() {
			out.Reports[i], out.Settled = pts[i].c.total(), true
			mark.Mark(name, "settled")
		})
	}
	for _, in := range cfg.Incs {
		clock.After(points[in.Point], in.At, pts[in.Point].handIn(in.Tins))
	}
	return out
}

// Scenario runs one config in a simulated world with these faults.
func Scenario(seed uint64, cfg Config, faults []sim.Fault, runUntil int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntil)
	return out, w
}

// AllReport is true when every point reports the total of every batch handed in.
func (o Outcome) AllReport() bool {
	return o.Settled && !slices.ContainsFunc(o.Reports[:], func(n int64) bool { return n != o.HandedIn })
}
