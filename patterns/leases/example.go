package main

import "github.com/ljammula/software-design-patterns/sim"

// Net is the network the example needs.
type Net interface {
	Send(from, to string, msg any)
	AddNode(name string, h sim.Handler)
}

// Clock is the time source and the timers the example needs.
type Clock interface {
	Now() int64
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Scenario is what the example is run against: when the inspector sends the change, and how slow the display's own
// clock runs, in parts per thousand of true time.
type Scenario struct {
	WriteAt         int64
	SlowPerThousand int64
}

// Config picks how the server and the display handle the copy. With Lease false the display keeps its copy
// until the server tells it to drop it, and the server applies a change at once. With Lease true the server
// gives the display a copy for TermMs, and before it applies a change it waits for the display to give the copy
// up or for the lease to run out, plus AllowanceMs for a display clock that runs slow.
type Config struct {
	Lease       bool
	AllowanceMs int64
}

// Read is one look the display took at its copy of the limit.
type Read struct {
	Start   int64
	Done    bool  // the display answered the read
	Value   int64 // the limit it showed
	Version int64 // the version of that limit
}

// Outcome is what the inspector and the display saw. It fills in as the simulation runs.
type Outcome struct {
	SentAt   int64 // when the inspector sent the change
	AckAt    int64 // when the inspector got its answer, 0 while it has none
	Applied  int64 // when the server applied the change, 0 while it has not
	Reads    []Read
	NewValue int64
}

const (
	inspector    = "inspector"
	server       = "server"
	display      = "display"
	termMs       = 1000 // how long a lease lasts
	readEveryMs  = 50   // the display looks at its copy this often
	lastReadMs   = 3000
	oldLimit     = 80
	oldVersion   = 1
	newVersion   = 2
	readTimeout  = 100 // a read with no answer after this long is given up
	noExpiryFlag = -1
)

type fetch struct{ Read int }

type grant struct {
	Read    int
	Value   int64
	Version int64
	TermMs  int64 // 0: no lease, the copy stays until the server says otherwise
}

type deny struct{ Read int }

type change struct{ Value int64 }

type changed struct{}

type invalidate struct{ Version int64 }

type invalidated struct{ Version int64 }

// srv is the office server. It holds the limit and the one display's lease.
type srv struct {
	net      Net
	clock    Clock
	mark     Marker
	cfg      Config
	out      *Outcome
	value    int64
	version  int64
	holder   bool
	leaseEnd int64 // when the server counts the display's lease as over
	pending  *change
	marked   bool
}

func (s *srv) Receive(from string, msg any) {
	switch m := msg.(type) {
	case fetch:
		s.onFetch(from, m)
	case change:
		s.onChange(m)
	case invalidated:
		if s.pending != nil && m.Version == s.version+1 {
			s.apply()
		}
	}
}

func (s *srv) onFetch(from string, m fetch) {
	if s.pending != nil {
		s.net.Send(server, from, deny{Read: m.Read})
		return
	}
	g := grant{Read: m.Read, Value: s.value, Version: s.version}
	if s.cfg.Lease {
		g.TermMs = termMs
		s.leaseEnd = s.clock.Now() + termMs + s.cfg.AllowanceMs
	}
	s.holder = true
	if !s.marked {
		s.marked = true
		s.mark.Mark(server, "leased")
	}
	s.net.Send(server, from, g)
}

func (s *srv) onChange(m change) {
	if !s.cfg.Lease {
		s.pending = &m
		s.apply() // no lease to wait for: apply now and tell the display afterwards, once
		s.net.Send(server, display, invalidate{Version: s.version})
		return
	}
	if !s.holder || s.clock.Now() >= s.leaseEnd {
		s.pending = &m
		s.apply()
		return
	}
	s.pending = &m
	s.net.Send(server, display, invalidate{Version: s.version + 1})
	s.clock.After(server, s.leaseEnd-s.clock.Now(), func() {
		if s.pending != nil {
			s.apply()
		}
	})
}

// apply makes the pending change and tells the inspector.
func (s *srv) apply() {
	s.value, s.version = s.pending.Value, s.version+1
	s.pending, s.holder = nil, false
	s.out.Applied = s.clock.Now()
	s.mark.Mark(server, "applied")
	s.net.Send(server, inspector, changed{})
}

// board is the lobby display. It shows its copy of the limit and takes a look at it every readEveryMs.
type board struct {
	net      Net
	clock    Clock
	mark     Marker
	out      *Outcome
	have     bool
	value    int64
	version  int64
	expires  int64   // by the display's own clock; noExpiryFlag means never
	floor    int64   // the lowest version it still accepts
	slow     int64   // the display's clock loses this many ms in every thousand
	sentAt   []int64 // by the display's own clock
	markedRA bool
}

// ownNow is the display's reading of the time since it started: true time, slowed by its clock's error.
func (b *board) ownNow() int64 { return b.clock.Now() * (1000 - b.slow) / 1000 }

func (b *board) look(i int) {
	if b.have && (b.expires == noExpiryFlag || b.ownNow() < b.expires) {
		b.finish(i, b.value, b.version)
		return
	}
	b.have = false
	b.sentAt[i] = b.ownNow()
	b.net.Send(display, server, fetch{Read: i})
}

func (b *board) finish(i int, value, version int64) {
	r := &b.out.Reads[i]
	r.Done, r.Value, r.Version = true, value, version
	if b.out.AckAt > 0 && r.Start >= b.out.AckAt && !b.markedRA {
		b.markedRA = true
		b.mark.Mark(display, "read_after_ack")
	}
}

func (b *board) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case grant:
		b.onGrant(m)
	case invalidate:
		b.have = false
		b.floor = max(b.floor, m.Version)
		b.net.Send(display, server, invalidated{Version: m.Version})
	}
}

func (b *board) onGrant(g grant) {
	if g.Version < b.floor || b.clock.Now()-b.out.Reads[g.Read].Start > readTimeout {
		return // an older copy than one the server has withdrawn, or an answer to a read already given up
	}
	b.have, b.value, b.version = true, g.Value, g.Version
	b.expires = noExpiryFlag
	if g.TermMs > 0 {
		b.expires = b.sentAt[g.Read] + g.TermMs // counted from when the request left, so the reply's delay is not trusted
	}
	b.finish(g.Read, g.Value, g.Version)
}

// inspectorNode is the inspector: it sends the change once and waits for the answer.
type inspectorNode struct {
	clock Clock
	out   *Outcome
}

func (n *inspectorNode) Receive(_ string, msg any) {
	if _, ok := msg.(changed); ok {
		n.out.AckAt = n.clock.Now()
	}
}

// Run registers the server, the display and the inspector, starts the display's reads at time 0 and has the
// inspector send the change at the scenario's WriteAt. The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config, sc Scenario, newLimit int64) *Outcome {
	out := &Outcome{SentAt: sc.WriteAt, NewValue: newLimit}
	net.AddNode(server, &srv{net: net, clock: clock, mark: mark, cfg: cfg, out: out, value: oldLimit, version: oldVersion})
	reads := int(lastReadMs/readEveryMs) + 1
	b := &board{net: net, clock: clock, mark: mark, out: out, slow: sc.SlowPerThousand, sentAt: make([]int64, reads)}
	net.AddNode(display, b)
	net.AddNode(inspector, &inspectorNode{clock: clock, out: out})
	for i := 0; i < reads; i++ {
		out.Reads = append(out.Reads, Read{Start: int64(i) * readEveryMs})
		clock.After(display, int64(i)*readEveryMs, func() { b.look(i) })
	}
	clock.After(inspector, sc.WriteAt, func() {
		mark.Mark(inspector, "change_sent")
		net.Send(inspector, server, change{Value: newLimit})
	})
	return out
}

// Simulate runs one config in a simulated world with the given faults.
func Simulate(seed uint64, cfg Config, sc Scenario, faults []sim.Fault, until, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults, MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg, sc, 60)
	w.Run(until)
	return out, w
}

// AfterAck counts the reads that started after the inspector's answer: how many there were, how many of those the
// display answered with a limit older than the new one, and how many got no answer.
func AfterAck(o Outcome) (reads, stale, unanswered int) {
	if o.AckAt == 0 {
		return 0, 0, 0
	}
	for _, r := range o.Reads {
		if r.Start < o.AckAt {
			continue
		}
		reads++
		switch {
		case !r.Done:
			unanswered++
		case r.Version < newVersion:
			stale++
		}
	}
	return reads, stale, unanswered
}
