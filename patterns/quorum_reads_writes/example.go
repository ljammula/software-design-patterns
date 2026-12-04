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

// Config sizes the replica set: N copies, a write waits for W acks, a read waits for R replies.
type Config struct{ N, W, R int }

// Outcome is what the two clients saw. It fills in as the simulation runs.
type Outcome struct {
	WriteAcked bool
	ReadDone   bool
	Value      string
	Version    int64
}

const (
	flagKey   = "dark-mode"
	timeoutMs = 100
	readAtMs  = 100
)

type writeReq struct {
	ID      int64
	Key     string
	Value   string
	Version int64
}

type writeAck struct{ ID int64 }

type readReq struct {
	ID  int64
	Key string
}

type readResp struct {
	ID      int64
	Value   string
	Version int64
}

// replica stores one copy of the flag and keeps the higher version.
type replica struct {
	name    string
	net     Net
	value   string
	version int64
}

func (r *replica) Receive(from string, msg any) {
	switch m := msg.(type) {
	case writeReq:
		if m.Version > r.version {
			r.value, r.version = m.Value, m.Version
		}
		r.net.Send(r.name, from, writeAck{ID: m.ID})
	case readReq:
		r.net.Send(r.name, from, readResp{ID: m.ID, Value: r.value, Version: r.version})
	}
}

// pending is the one operation a client is waiting on.
type pending struct {
	id   int64
	need int
	got  int
	done bool
	best readResp
}

// client coordinates writes and reads over the replicas.
type client struct {
	name     string
	net      Net
	clock    Clock
	mark     Marker
	cfg      Config
	replicas []string
	out      *Outcome
	nextID   int64
	op       *pending
}

func (c *client) begin(need int) *pending {
	c.nextID++
	c.op = &pending{id: c.nextID, need: need}
	op := c.op
	c.clock.After(c.name, timeoutMs, func() { op.done = true })
	return c.op
}

// write sends version 2 of the flag to every replica and counts the first W acks.
func (c *client) write() {
	op := c.begin(c.cfg.W)
	c.mark.Mark(c.name, "write")
	for _, to := range c.replicas {
		c.net.Send(c.name, to, writeReq{ID: op.id, Key: flagKey, Value: "on", Version: 2})
	}
}

// read asks every replica and settles on the first R replies.
func (c *client) read() {
	op := c.begin(c.cfg.R)
	c.mark.Mark(c.name, "read")
	for _, to := range c.replicas {
		c.net.Send(c.name, to, readReq{ID: op.id, Key: flagKey})
	}
}

func (c *client) Receive(from string, msg any) {
	op := c.op
	if op == nil || op.done {
		return
	}
	switch m := msg.(type) {
	case writeAck:
		if m.ID == op.id {
			c.onAck(op)
		}
	case readResp:
		if m.ID == op.id {
			c.onResp(op, m)
		}
	}
}

func (c *client) onAck(op *pending) {
	op.got++
	if op.got < op.need {
		return
	}
	op.done = true
	c.out.WriteAcked = true
	c.mark.Mark(c.name, "write_acked")
}

func (c *client) onResp(op *pending, m readResp) {
	op.got++
	if m.Version > op.best.Version {
		op.best = m
	}
	if op.got < op.need {
		return
	}
	op.done = true
	c.out.ReadDone, c.out.Value, c.out.Version = true, op.best.Value, op.best.Version
	c.mark.Mark(c.name, "read_resolved")
}

// Run registers the replicas and the two clients and schedules the write at time 0 and the
// read at time 100. The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	names := make([]string, cfg.N)
	for i := range names {
		names[i] = "r" + strconv.Itoa(i+1)
		net.AddNode(names[i], &replica{name: names[i], net: net, value: "off", version: 1})
	}
	for _, role := range []string{"writer", "reader"} {
		c := &client{name: role, net: net, clock: clock, mark: mark, cfg: cfg, replicas: names, out: out}
		net.AddNode(role, c)
		if role == "writer" {
			clock.After(role, 0, c.write)
		} else {
			clock.After(role, readAtMs, c.read)
		}
	}
	return out
}

// scenarioFaults make the reader see a stale copy by network behaviour alone: r3 receives the
// write 400 to 500 ms late, the reader cannot reach r1, and the link to r2 is slow.
func scenarioFaults() []sim.Fault {
	return []sim.Fault{
		sim.Delay("writer", "r3", 0, 1000, 400, 500),
		sim.Partition("reader", "r1", 0, 1000),
		sim.Delay("reader", "r2", 0, 1000, 20, 30),
		sim.Delay("r2", "reader", 0, 1000, 20, 30),
	}
}

// Scenario runs one config in a simulated world with those faults.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: scenarioFaults()})
	out := Run(w, w, w.Log, cfg)
	w.Run(1000)
	return out, w
}
