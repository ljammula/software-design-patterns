package main

import (
	"strings"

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

// Edit is one change to an item's description, sent by the editor At ms into the run.
type Edit struct {
	At         int64
	Key, Title string
}

// Config is one run. The app takes each edit, stores it in the database and waits for the database to confirm.
// Without Derive the app then writes the search index itself. With Derive it writes only the database, and the
// index reads the database's change log every PollMs. At AuditMs the run marks the point where the two are compared.
// FixedDelayMs, when not zero, makes every message take exactly that long; otherwise each takes 1 to 10 ms.
type Config struct {
	Derive       bool
	Edits        []Edit
	PollMs       int64
	AuditMs      int64
	FixedDelayMs int64
}

// Outcome is what the run came to. Record is the database's content, Index the search index's; Index should be
// Derived of every Record entry. ConsistentAt is the time since which that has held, or -1 while it does not.
type Outcome struct {
	Record       map[string]string
	Index        map[string]string
	Acked        int // edits the editor saw confirmed
	ConsistentAt int64
}

// Derived is the search text kept in the index for an item description: the description in lower case.
func Derived(title string) string { return strings.ToLower(title) }

// Consistent is true when the index holds exactly the derived text of every item in the database.
func (o *Outcome) Consistent() bool {
	if len(o.Index) != len(o.Record) {
		return false
	}
	for _, k := range sim.SortedKeys(o.Record) {
		if got, ok := o.Index[k]; !ok || got != Derived(o.Record[k]) {
			return false
		}
	}
	return true
}

func (o *Outcome) observe(now int64) {
	switch {
	case !o.Consistent():
		o.ConsistentAt = -1
	case o.ConsistentAt < 0:
		o.ConsistentAt = now
	}
}

const (
	editorNode = "editor"
	appNode    = "app"
	dbNode     = "db"
	indexNode  = "index"
)

type editReq struct {
	ID         int
	Key, Title string
}

type editAck struct{ ID int }

type dbWrite struct {
	ID         int
	Key, Title string
}

type dbAck struct{ ID int }

type indexWrite struct{ Key, Title string }

// change is one entry of the database's change log; Seq counts from 1.
type change struct {
	Seq        int
	Key, Title string
}

type fetchReq struct{ From int }

type fetchResp struct {
	Changes []change
	Next    int
}

// app stores each edit, then (without a derived index) writes the index. What it has not finished is in
// memory only, so a crash forgets it.
type app struct {
	net     Net
	cfg     Config
	pending map[int]Edit
}

func (a *app) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case editReq:
		a.pending[m.ID] = Edit{Key: m.Key, Title: m.Title}
		a.net.Send(appNode, dbNode, dbWrite{ID: m.ID, Key: m.Key, Title: m.Title})
	case dbAck:
		e, ok := a.pending[m.ID]
		if !ok {
			return
		}
		delete(a.pending, m.ID)
		if !a.cfg.Derive {
			a.net.Send(appNode, indexNode, indexWrite{Key: e.Key, Title: e.Title})
		}
		a.net.Send(appNode, editorNode, editAck{ID: m.ID})
	}
}

// Restart is the app coming back after a crash: it remembers no edit that was in flight.
func (a *app) Restart() { a.pending = map[int]Edit{} }

// database is the system of record. It survives crashes and keeps an ordered log of every change.
type database struct {
	net    Net
	clock  Clock
	mark   Marker
	out    *Outcome
	log    []change
	marked bool
}

func (d *database) Receive(from string, msg any) {
	switch m := msg.(type) {
	case dbWrite:
		d.out.Record[m.Key] = m.Title
		d.log = append(d.log, change{Seq: len(d.log) + 1, Key: m.Key, Title: m.Title})
		d.out.observe(d.clock.Now())
		if !d.marked {
			d.marked = true
			d.mark.Mark(dbNode, "edit_stored")
		}
		d.net.Send(dbNode, from, dbAck{ID: m.ID})
	case fetchReq:
		rest := append([]change(nil), d.log[m.From:]...)
		d.net.Send(dbNode, from, fetchResp{Changes: rest, Next: len(d.log)})
	}
}

// searchIndex holds the derived text per item. A crash empties it. With Derive it rebuilds from the change log.
type searchIndex struct {
	net    Net
	clock  Clock
	mark   Marker
	cfg    Config
	out    *Outcome
	offset int
	marked bool
}

func (s *searchIndex) set(key, title string) {
	s.out.Index[key] = Derived(title)
	s.out.observe(s.clock.Now())
	if !s.marked {
		s.marked = true
		s.mark.Mark(indexNode, "index_updated")
	}
}

func (s *searchIndex) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case indexWrite:
		s.set(m.Key, m.Title)
	case fetchResp:
		for _, c := range m.Changes {
			s.set(c.Key, c.Title)
		}
		s.offset = m.Next
	}
}

// poll asks the database for the changes after the last one the index has applied, and asks again later.
func (s *searchIndex) poll() {
	s.net.Send(indexNode, dbNode, fetchReq{From: s.offset})
	s.clock.After(indexNode, s.cfg.PollMs, s.poll)
}

// Restart empties the index and, when it is derived, starts reading the log again from the beginning.
func (s *searchIndex) Restart() {
	clear(s.out.Index)
	s.offset = 0
	s.out.observe(s.clock.Now())
	if s.cfg.Derive {
		s.clock.After(indexNode, s.cfg.PollMs, s.poll)
	}
}

// editor sends the edits on schedule and counts the confirmations.
type editor struct{ out *Outcome }

func (e *editor) Receive(_ string, msg any) {
	if _, ok := msg.(editAck); ok {
		e.out.Acked++
	}
}

// Run registers the four nodes and schedules every edit, the index's polling and the audit mark. The result
// fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{Record: map[string]string{}, Index: map[string]string{}}
	net.AddNode(editorNode, &editor{out: out})
	net.AddNode(appNode, &app{net: net, cfg: cfg, pending: map[int]Edit{}})
	net.AddNode(dbNode, &database{net: net, clock: clock, mark: mark, out: out})
	idx := &searchIndex{net: net, clock: clock, mark: mark, cfg: cfg, out: out}
	net.AddNode(indexNode, idx)
	for i, e := range cfg.Edits {
		clock.After(editorNode, e.At, func() { net.Send(editorNode, appNode, editReq{ID: i + 1, Key: e.Key, Title: e.Title}) })
	}
	if cfg.Derive {
		clock.After(indexNode, cfg.PollMs, idx.poll)
	}
	clock.After(editorNode, cfg.AuditMs, func() { mark.Mark(editorNode, "audit") })
	return out
}

// Scenario runs one config in a simulated world with the given faults. The cap is the event cap, 0 for the
// world's default.
func Scenario(seed uint64, cfg Config, faults []sim.Fault, runUntilMs, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults, MaxEvents: maxEvents, DelayLo: cfg.FixedDelayMs, DelayHi: cfg.FixedDelayMs})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}
