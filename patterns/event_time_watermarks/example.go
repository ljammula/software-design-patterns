package main

import (
	"slices"
	"strconv"

	"github.com/ljammula/software-design-patterns/sim"
)

// Net is the network the example needs.
type Net interface {
	Send(from, to string, msg any)
	AddNode(name string, h sim.Handler)
}

// Clock is the timer source the example needs.
type Clock interface {
	Now() int64
	After(node string, ms int64, fn func())
}

// Marker records stage boundaries and window results for diagrams.
type Marker interface {
	Mark(node, tag string)
	Result(node, name, data string)
}

// Coin decides, with a stated chance in a thousand, whether a gauge took a reading at a tick.
type Coin interface {
	PerThousand(p int64) bool
}

// Config is one run: Windows windows of windowMs, counted either by arrival time or, when EventTime is set,
// by event time with the window emitted once the watermark is LatenessMs past its end.
type Config struct {
	Windows    int
	EventTime  bool
	LatenessMs int64
}

// Emission is one window's count as the desk emitted it.
type Emission struct {
	Window int
	Count  int64
	AtMs   int64
}

// Outcome is what the huts sent and the desk emitted. It fills in as the simulation runs.
type Outcome struct {
	True     []int64    // readings each event-time window really holds, indexed by window
	Emitted  []Emission // in emission order
	PeakHeld int64      // most readings held in windows not yet emitted
	Late     int64      // readings that arrived after their event-time window was emitted
}

const (
	windowMs     = 100
	tickMs       = 20
	readUntilMs  = 80 // a gauge reads only in the first 80 ms of a window, so ordinary delays never cross a boundary
	readPerMille = 700
	huts         = 3
	tailMs       = 1000 // ticks go on this long after the last window, so every watermark can pass
	maxWindows   = 64
	deskNode     = "desk"
)

type tickMsg struct {
	Src     int
	T       int64
	Reading bool
}

// hutName is the name of hut i (counting from 1).
func hutName(i int) string { return "hut-" + strconv.Itoa(i) }

// hut ticks every tickMs. A tick may carry a reading; every tick says "nothing older than T is still to come from me".
type hut struct {
	index int
	net   Net
	clock Clock
	mark  Marker
	coin  Coin
	cfg   Config
	out   *Outcome
	first *bool
}

func (h *hut) Receive(string, any) {}

func (h *hut) tick(t int64) {
	reading := t < int64(h.cfg.Windows)*windowMs && t%windowMs < readUntilMs && h.coin.PerThousand(readPerMille)
	if reading {
		h.out.True[t/windowMs]++
		if !*h.first {
			*h.first = true
			h.mark.Mark(hutName(h.index), "reading")
		}
	}
	h.net.Send(hutName(h.index), deskNode, tickMsg{Src: h.index, T: t, Reading: reading})
	if next := t + tickMs; next <= int64(h.cfg.Windows)*windowMs+tailMs {
		h.clock.After(hutName(h.index), tickMs, func() { h.tick(next) })
	}
}

// desk counts readings per window. Counting by arrival time, it emits a window when its own clock reaches the
// window's end. Counting by event time, it keeps for each hut the newest event time heard; the watermark is the
// smallest of those, and a window is emitted once the watermark is LatenessMs past the window's end.
type desk struct {
	clock  Clock
	mark   Marker
	cfg    Config
	out    *Outcome
	counts [maxWindows]int64
	newest [huts]int64
	next   int // event-time mode: the first window not yet emitted
	held   int64
	marked []string
}

// first is true the first time it is asked about a tag.
func (d *desk) first(tag string) bool {
	if slices.Contains(d.marked, tag) {
		return false
	}
	d.marked = append(d.marked, tag)
	return true
}

func (d *desk) Receive(_ string, msg any) {
	m, ok := msg.(tickMsg)
	if !ok {
		return
	}
	if d.cfg.EventTime {
		d.byEventTime(m)
	} else {
		d.byArrival(m)
	}
}

// noteReading counts a reading in window j and marks the first reading that arrived in a later window than it was taken in.
func (d *desk) noteReading(j int, m tickMsg) {
	d.counts[j]++
	d.held++
	d.out.PeakHeld = max(d.out.PeakHeld, d.held)
	if d.clock.Now()/windowMs > m.T/windowMs && d.first("lag") {
		d.mark.Mark(deskNode, "lag")
	}
}

func (d *desk) byArrival(m tickMsg) {
	if !m.Reading {
		return
	}
	j := int(d.clock.Now() / windowMs)
	d.noteReading(j, m)
	if d.counts[j] == 1 {
		d.clock.After(deskNode, int64(j+1)*windowMs-d.clock.Now(), func() { d.emit(j) })
	}
}

func (d *desk) byEventTime(m tickMsg) {
	d.newest[m.Src-1] = max(d.newest[m.Src-1], m.T)
	if m.Reading {
		j := int(m.T / windowMs)
		if j < d.next {
			d.out.Late++
		} else {
			d.noteReading(j, m)
		}
	}
	wm := slices.Min(d.newest[:])
	for d.next < maxWindows && int64(d.next+1)*windowMs+d.cfg.LatenessMs <= wm {
		if d.first("watermark") {
			d.mark.Mark(deskNode, "watermark")
		}
		if d.counts[d.next] > 0 {
			d.emit(d.next)
		}
		d.next++
	}
}

func (d *desk) emit(j int) {
	d.out.Emitted = append(d.out.Emitted, Emission{Window: j, Count: d.counts[j], AtMs: d.clock.Now()})
	d.held -= d.counts[j]
	if d.first("emit") {
		d.mark.Mark(deskNode, "emit")
	}
	d.mark.Result(deskNode, "window "+strconv.Itoa(j), "count="+strconv.FormatInt(d.counts[j], 10))
}

// Run registers the huts and the desk and starts the huts' ticks at time 0. The result fills in while the
// caller runs the clock.
func Run(net Net, clock Clock, mark Marker, coin Coin, cfg Config) *Outcome {
	out := &Outcome{True: make([]int64, maxWindows)}
	d := &desk{clock: clock, mark: mark, cfg: cfg, out: out}
	for i := range d.newest {
		d.newest[i] = -1
	}
	net.AddNode(deskNode, d)
	sent := false
	for i := 1; i <= huts; i++ {
		h := &hut{index: i, net: net, clock: clock, mark: mark, coin: coin, cfg: cfg, out: out, first: &sent}
		net.AddNode(hutName(i), h)
		clock.After(hutName(i), 0, func() { h.tick(0) })
	}
	return out
}

// HorizonMs is how long a world runs so that every tick, even a delayed one, has arrived.
func HorizonMs(cfg Config) int64 { return int64(cfg.Windows)*windowMs + tailMs + 1000 }

// Scenario runs one config in a simulated world with the given faults.
func Scenario(seed uint64, cfg Config, faults []sim.Fault) (*Outcome, *sim.World) {
	return scenarioCapped(seed, cfg, faults, 0)
}

// scenarioCapped is Scenario with an event cap; 0 means the world's default.
func scenarioCapped(seed uint64, cfg Config, faults []sim.Fault, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults, MaxEvents: maxEvents})
	out := Run(w, w, w.Log, w.Stream("workload"), cfg)
	w.Run(HorizonMs(cfg))
	return out, w
}

// Right is how many emitted windows carry the true count for their window.
func Right(o Outcome) int {
	n := 0
	for _, e := range o.Emitted {
		if e.Count == o.True[e.Window] {
			n++
		}
	}
	return n
}
