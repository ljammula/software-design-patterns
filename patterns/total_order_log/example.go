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

// Kinds of price change. They do not commute: adding 3 then doubling is not doubling then adding 3.
const (
	KindAdd    = "add"
	KindDouble = "double"
)

const (
	windows       = 3
	startPrice    = 10
	sequencerName = "sequencer"
)

// Update is one change to the day's pass price, sent by a manager At ms after time 0.
type Update struct {
	Manager string
	At      int64
	Kind    string
	Arg     int
}

// Config is one run. Sequenced makes the managers send to the sequencer, which numbers each update and sends
// it to every window; otherwise each manager sends straight to every window.
type Config struct {
	Sequenced bool
	Updates   []Update
}

// WindowState is what one window ended with.
type WindowState struct {
	Name    string
	Price   int
	Applied []int // the ids of the updates in the order the window applied them; id n is the nth update sent
	DoneAt  int64 // when the last update was applied; 0 until then
}

// Outcome is what the windows ended with. It fills in as the simulation runs.
type Outcome struct {
	Total   int
	Windows []*WindowState
	done    int
	early   bool // a window has received an update that belongs before one it already holds
}

// apply changes a price.
func apply(price int, kind string, arg int) int {
	if kind == KindDouble {
		return price * 2
	}
	return price + arg
}

type update struct {
	ID   int
	Kind string
	Arg  int
}

type sequenced struct {
	Seq int
	U   update
}

// sequencer gives each update it receives the next number and sends it to every window.
type sequencer struct {
	net  Net
	mark Marker
	next int
}

func (s *sequencer) Receive(_ string, msg any) {
	u, ok := msg.(update)
	if !ok {
		return
	}
	s.next++
	if s.next == 1 {
		s.mark.Mark(sequencerName, "ordered")
	}
	for i := 1; i <= windows; i++ {
		s.net.Send(sequencerName, windowName(i), sequenced{Seq: s.next, U: u})
	}
}

func windowName(i int) string { return "window-" + strconv.Itoa(i) }

// window keeps the price. A plain update is applied on arrival; a numbered one waits until every lower number
// has been applied.
type window struct {
	net     Net
	clock   Clock
	mark    Marker
	out     *Outcome
	state   *WindowState
	highest int
	waiting []sequenced
	nextSeq int
}

func (w *window) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case update:
		w.noteArrival(m.ID)
		w.applyUpdate(m)
	case sequenced:
		w.noteArrival(m.Seq)
		w.waiting = append(w.waiting, m)
		w.drain()
	}
}

// noteArrival marks the first time any window receives a number below one it already holds.
func (w *window) noteArrival(n int) {
	if n < w.highest && !w.out.early {
		w.out.early = true
		w.mark.Mark(w.state.Name, "out_of_order")
	}
	w.highest = max(w.highest, n)
}

// drain applies waiting numbered updates for as long as the next number is among them.
func (w *window) drain() {
	for {
		i := w.find(w.nextSeq + 1)
		if i < 0 {
			return
		}
		m := w.waiting[i]
		w.waiting = append(w.waiting[:i], w.waiting[i+1:]...)
		w.nextSeq++
		w.applyUpdate(m.U)
	}
}

func (w *window) find(seq int) int {
	for i, m := range w.waiting {
		if m.Seq == seq {
			return i
		}
	}
	return -1
}

func (w *window) applyUpdate(u update) {
	w.state.Price = apply(w.state.Price, u.Kind, u.Arg)
	w.state.Applied = append(w.state.Applied, u.ID)
	if len(w.state.Applied) < w.out.Total {
		return
	}
	w.state.DoneAt = w.clock.Now()
	w.out.done++
	if w.out.done == windows {
		w.mark.Mark(w.state.Name, "all_applied")
	}
}

// manager sends its updates, at their times, to the sequencer or to every window.
type manager struct {
	name string
	net  Net
	mark Marker
	cfg  Config
	sent *int
}

func (m *manager) send(id int, u Update) {
	if *m.sent == 0 {
		m.mark.Mark(m.name, "send")
	}
	*m.sent++
	msg := update{ID: id, Kind: u.Kind, Arg: u.Arg}
	if m.cfg.Sequenced {
		m.net.Send(m.name, sequencerName, msg)
		return
	}
	for i := 1; i <= windows; i++ {
		m.net.Send(m.name, windowName(i), msg)
	}
}

// Run registers the windows, the sequencer and the managers and schedules every update. The result fills in
// while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{Total: len(cfg.Updates)}
	for i := 1; i <= windows; i++ {
		st := &WindowState{Name: windowName(i), Price: startPrice}
		out.Windows = append(out.Windows, st)
		net.AddNode(st.Name, &window{net: net, clock: clock, mark: mark, out: out, state: st})
	}
	net.AddNode(sequencerName, &sequencer{net: net, mark: mark})
	sent := 0
	managers := map[string]*manager{}
	for id, u := range cfg.Updates {
		m, ok := managers[u.Manager]
		if !ok {
			m = &manager{name: u.Manager, net: net, mark: mark, cfg: cfg, sent: &sent}
			managers[u.Manager] = m
			net.AddNode(u.Manager, silent{})
		}
		clock.After(u.Manager, u.At, func() { m.send(id+1, u) })
	}
	return out
}

// silent is a node that takes no messages: managers only send.
type silent struct{}

func (silent) Receive(string, any) {}
