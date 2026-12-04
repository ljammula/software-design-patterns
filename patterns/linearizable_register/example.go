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

// Levels of the avalanche warning, as register values.
const (
	green = 0
	red   = 1
)

// LevelName is the level's word.
func LevelName(v int) string {
	if v == red {
		return "red"
	}
	return "green"
}

const (
	writerName = "warden"
	quorumSize = 2
	posts      = 3
)

// Reader is one hiker's single read. It starts At ms after time 0, or, when Follows names another
// hiker, Gap ms after that hiker's read has returned.
type Reader struct {
	Name    string
	At      int64
	Follows string
	Gap     int64
}

// Config is one run. WriteBack makes a read store the newest value it found on a quorum before it returns.
type Config struct {
	WriteBack bool
	WriteAt   int64
	Readers   []Reader
}

// Op is one operation as the history records it. A write that has not returned has Done false.
type Op struct {
	Client     string
	Write      bool
	Value      int // the value written, or the value a read returned
	Start, End int64
	Done       bool
}

// Outcome is the history of the run. It fills in as the simulation runs.
type Outcome struct {
	Ops []Op
}

type query struct{ ID int64 }

type queryReply struct {
	ID    int64
	Stamp int64
	Value int
}

type store struct {
	ID    int64
	Stamp int64
	Value int
}

type storeAck struct{ ID int64 }

// post keeps one copy of the level and the stamp of the write that produced it. It keeps the higher stamp.
type post struct {
	name  string
	net   Net
	stamp int64
	value int
}

func (p *post) Receive(from string, msg any) {
	switch m := msg.(type) {
	case query:
		p.net.Send(p.name, from, queryReply{ID: m.ID, Stamp: p.stamp, Value: p.value})
	case store:
		if m.Stamp > p.stamp {
			p.stamp, p.value = m.Stamp, m.Value
		}
		p.net.Send(p.name, from, storeAck{ID: m.ID})
	}
}

// phase is what a client is waiting for: replies from a quorum.
type phase struct {
	id   int64
	got  int
	best queryReply
}

// client runs one operation at a time: a write, or a read of one or two phases.
type client struct {
	name   string
	slot   int // index among the readers, for marks
	net    Net
	clock  Clock
	mark   Marker
	cfg    Config
	out    *Outcome
	op     int // index of the current op in out.Ops
	nextID int64
	cur    *phase
	after  []func() // run when this client's op has returned
}

func (c *client) begin(write bool, value int) {
	c.out.Ops = append(c.out.Ops, Op{Client: c.name, Write: write, Value: value, Start: c.clock.Now()})
	c.op = len(c.out.Ops) - 1
}

func (c *client) ask(msg func(id int64) any) {
	c.nextID++
	c.cur = &phase{id: c.nextID}
	for i := 1; i <= posts; i++ {
		c.net.Send(c.name, postName(i), msg(c.cur.id))
	}
}

func postName(i int) string { return "radio-" + strconv.Itoa(i) }

// write stores the red level, stamp 1, on every post and waits for a quorum of acknowledgements.
func (c *client) write() {
	c.begin(true, red)
	c.mark.Mark(c.name, "write")
	c.ask(func(id int64) any { return store{ID: id, Stamp: 1, Value: red} })
}

// read asks every post for its copy and settles on the newest of the first quorum of replies.
func (c *client) read() {
	c.begin(false, 0)
	c.markStart()
	c.ask(func(id int64) any { return query{ID: id} })
}

func (c *client) markStart() {
	switch c.slot {
	case 0:
		c.mark.Mark(c.name, "read_first")
	case 1:
		c.mark.Mark(c.name, "read_second")
	}
}

func (c *client) markDone() {
	switch c.slot {
	case 0:
		c.mark.Mark(c.name, "read_first_done")
	case 1:
		c.mark.Mark(c.name, "read_second_done")
	}
}

func (c *client) Receive(_ string, msg any) {
	if c.cur == nil {
		return
	}
	switch m := msg.(type) {
	case queryReply:
		if m.ID == c.cur.id {
			c.onReply(m)
		}
	case storeAck:
		if m.ID == c.cur.id {
			c.onAck()
		}
	}
}

func (c *client) onReply(m queryReply) {
	p := c.cur
	p.got++
	if m.Stamp >= p.best.Stamp {
		p.best = m
	}
	if p.got != quorumSize {
		return
	}
	if !c.cfg.WriteBack {
		c.finishRead(p.best.Value)
		return
	}
	best := p.best
	c.out.Ops[c.op].Value = best.Value // what the read will return once it has written back
	c.ask(func(id int64) any { return store{ID: id, Stamp: best.Stamp, Value: best.Value} })
}

func (c *client) onAck() {
	p := c.cur
	p.got++
	if p.got != quorumSize {
		return
	}
	if c.out.Ops[c.op].Write {
		c.finish()
		return
	}
	c.finishRead(c.out.Ops[c.op].Value)
}

func (c *client) finishRead(value int) {
	c.out.Ops[c.op].Value = value
	c.finish()
	c.markDone()
}

func (c *client) finish() {
	c.cur = nil
	c.out.Ops[c.op].End, c.out.Ops[c.op].Done = c.clock.Now(), true
	for _, f := range c.after {
		f()
	}
}

// Run registers the posts and the clients and schedules the write and the reads. The history fills in
// while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	for i := 1; i <= posts; i++ {
		net.AddNode(postName(i), &post{name: postName(i), net: net, value: green})
	}
	w := &client{name: writerName, net: net, clock: clock, mark: mark, cfg: cfg, out: out}
	net.AddNode(writerName, w)
	clock.After(writerName, cfg.WriteAt, w.write)
	readers := make([]*client, len(cfg.Readers))
	for i, r := range cfg.Readers {
		readers[i] = &client{name: r.Name, slot: i, net: net, clock: clock, mark: mark, cfg: cfg, out: out}
		net.AddNode(r.Name, readers[i])
	}
	for i, r := range cfg.Readers {
		schedule(clock, readers, i, r)
	}
	return out
}

// schedule starts reader i at its time, or after the reader it follows has returned.
func schedule(clock Clock, readers []*client, i int, r Reader) {
	if r.Follows == "" {
		clock.After(r.Name, r.At, readers[i].read)
		return
	}
	for _, lead := range readers {
		if lead.name == r.Follows {
			lead.after = append(lead.after, func() { clock.After(r.Name, r.Gap, readers[i].read) })
		}
	}
}
