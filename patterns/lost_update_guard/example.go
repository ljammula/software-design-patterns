package main

import (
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

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

const (
	dbNode       = "board"
	startTally   = 12
	maxRetries   = 12
	startVersion = 1
)

// Config chooses what the board does with a write. With Guard it accepts a write only when the version
// the writer read is still the current one. Without it the board stores every write it receives.
type Config struct{ Guard bool }

// Helper is one worker: when it starts, how long it takes between reading the tally and writing the new
// total, and the number it adds in each of its updates.
type Helper struct {
	Name    string
	StartAt int64
	ThinkMs int64
	Adds    []int64
}

// Outcome is what the board and the helpers ended with. It fills in as the simulation runs.
type Outcome struct {
	Final     int64   // the tally on the board
	Version   int64   // the board's version of it
	Acked     []int64 // the number added by each update the board confirmed, in confirmation order
	Attempted int64   // updates the helpers set out to make
	GaveUp    int64   // updates a helper dropped after too many refusals
	Retries   int64   // reads a helper repeated because the board refused its write
	DoneAt    int64   // virtual ms of the last confirmation, 0 when none came
}

// Expected is the tally every confirmed update accounts for: the start plus each confirmed number.
func (o Outcome) Expected() int64 {
	total := int64(startTally)
	for _, a := range o.Acked {
		total += a
	}
	return total
}

type readReq struct{}

type readResp struct{ Tally, Version int64 }

// writeReq carries the new total and the version the helper read it at.
type writeReq struct{ Tally, ReadVersion int64 }

type writeResp struct {
	OK      bool
	Version int64
}

// board stores the tally and its version.
type board struct {
	net   Net
	mark  Marker
	cfg   Config
	out   *Outcome
	tally int64
	ver   int64
}

func (b *board) Receive(from string, msg any) {
	switch m := msg.(type) {
	case readReq:
		b.net.Send(dbNode, from, readResp{Tally: b.tally, Version: b.ver})
	case writeReq:
		if b.cfg.Guard && m.ReadVersion != b.ver {
			b.mark.Mark(dbNode, "conflict")
			b.net.Send(dbNode, from, writeResp{OK: false, Version: b.ver})
			return
		}
		b.tally, b.ver = m.Tally, b.ver+1
		b.out.Final, b.out.Version = b.tally, b.ver
		b.net.Send(dbNode, from, writeResp{OK: true, Version: b.ver})
	}
}

// helper makes its updates one after another: read the tally, wait, write the total plus its number back.
type helper struct {
	h       Helper
	net     Net
	clock   Clock
	mark    Marker
	out     *Outcome
	next    int   // index in h.Adds of the update in progress
	refused int64 // refusals the update in progress has had
}

func (p *helper) begin() {
	if p.next >= len(p.h.Adds) {
		return
	}
	p.mark.Mark(p.h.Name, "read")
	p.net.Send(p.h.Name, dbNode, readReq{})
}

func (p *helper) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case readResp:
		add := p.h.Adds[p.next]
		p.clock.After(p.h.Name, p.h.ThinkMs, func() {
			p.mark.Mark(p.h.Name, "write")
			p.net.Send(p.h.Name, dbNode, writeReq{Tally: m.Tally + add, ReadVersion: m.Version})
		})
	case writeResp:
		if m.OK {
			p.confirmed()
		} else {
			p.refusedWrite()
		}
	}
}

func (p *helper) confirmed() {
	p.mark.Mark(p.h.Name, "acknowledged")
	p.out.Acked = append(p.out.Acked, p.h.Adds[p.next])
	p.out.DoneAt = p.clock.Now()
	p.advance()
}

func (p *helper) refusedWrite() {
	p.refused++
	if p.refused > maxRetries {
		p.out.GaveUp++
		p.advance()
		return
	}
	p.out.Retries++
	p.begin()
}

func (p *helper) advance() {
	p.next++
	p.refused = 0
	p.begin()
}

// Run registers the board and the helpers and schedules each helper's first read. The result fills in
// while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config, helpers []Helper) *Outcome {
	out := &Outcome{Final: startTally, Version: startVersion}
	for _, h := range helpers {
		out.Attempted += int64(len(h.Adds))
	}
	net.AddNode(dbNode, &board{net: net, mark: mark, cfg: cfg, out: out, tally: startTally, ver: startVersion})
	for _, h := range helpers {
		p := &helper{h: h, net: net, clock: clock, mark: mark, out: out}
		net.AddNode(h.Name, p)
		clock.After(h.Name, h.StartAt, p.begin)
	}
	return out
}

// exampleHelpers are the two helpers of the example: Ana adds 3 and Ben adds 4, starting 2 ms apart.
// Each waits 10 ms between its read and its write, so both read before either write can arrive.
func exampleHelpers() []Helper {
	return []Helper{
		{Name: "ana", StartAt: 0, ThinkMs: 10, Adds: []int64{3}},
		{Name: "ben", StartAt: 2, ThinkMs: 10, Adds: []int64{4}},
	}
}

const runUntilMs = 2000

// Scenario runs the example's helpers against one board in a simulated world.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{})
	out := Run(w, w, w.Log, cfg, exampleHelpers())
	w.Run(runUntilMs)
	return out, w
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
