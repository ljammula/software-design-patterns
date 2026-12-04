package main

import "github.com/ljammula/software-design-patterns/sim"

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

// Node names. The leader takes every write and copies it to the two followers.
const (
	clientNode = "parent"
	leader     = "leader"
	follower2  = "r2"
	follower3  = "r3"
)

// Config picks which copy the read goes to and whether the client checks the answer against its own write.
// ReadAtMs is when the client reads, counted from the start of the run.
type Config struct {
	ReadFrom      string
	ReadAtMs      int64
	CheckOwnWrite bool
}

// Outcome is what the client saw. It fills in as the simulation runs.
type Outcome struct {
	WriteAcked     bool
	WrittenVersion int64
	ReadDone       bool
	AnsweredBy     string
	Value          string
	Version        int64
	Redirected     bool
}

const (
	oldStop  = "Elm St"
	newStop  = "Oak St"
	firstVer = 1
)

type writeReq struct{ Value string }

type writeAck struct{ Version int64 }

type copyReq struct {
	Value   string
	Version int64
}

type readReq struct{}

type readResp struct {
	Value   string
	Version int64
}

// replica stores one copy of the pickup stop. Only the leader takes writes; it numbers them and copies each one
// to its followers.
type replica struct {
	name      string
	net       Net
	followers []string
	value     string
	version   int64
}

func (r *replica) Receive(from string, msg any) {
	switch m := msg.(type) {
	case writeReq:
		r.value, r.version = m.Value, r.version+1
		r.net.Send(r.name, from, writeAck{Version: r.version})
		for _, f := range r.followers {
			r.net.Send(r.name, f, copyReq{Value: r.value, Version: r.version})
		}
	case copyReq:
		if m.Version > r.version {
			r.value, r.version = m.Value, m.Version
		}
	case readReq:
		r.net.Send(r.name, from, readResp{Value: r.value, Version: r.version})
	}
}

// client changes the stop once, then reloads it. With CheckOwnWrite it notes the version its write will get
// when it sends the write (the acknowledgement confirms it) and refuses an answer older than that.
type client struct {
	net  Net
	mark Marker
	cfg  Config
	out  *Outcome
	last int64
}

func (c *client) change() {
	c.mark.Mark(clientNode, "write")
	c.last = firstVer + 1 // the version this write will get, enforced from the moment it is sent
	c.net.Send(clientNode, leader, writeReq{Value: newStop})
}

func (c *client) reload() {
	c.mark.Mark(clientNode, "read")
	c.net.Send(clientNode, c.cfg.ReadFrom, readReq{})
}

func (c *client) Receive(from string, msg any) {
	switch m := msg.(type) {
	case writeAck:
		c.last = m.Version
		c.out.WriteAcked, c.out.WrittenVersion = true, m.Version
		c.mark.Mark(clientNode, "write_acked")
	case readResp:
		c.onRead(from, m)
	}
}

func (c *client) onRead(from string, m readResp) {
	if c.out.ReadDone {
		return
	}
	if c.cfg.CheckOwnWrite && m.Version < c.last && from != leader {
		c.out.Redirected = true
		c.mark.Mark(clientNode, "read_redirected")
		c.net.Send(clientNode, leader, readReq{})
		return
	}
	c.out.ReadDone, c.out.AnsweredBy, c.out.Value, c.out.Version = true, from, m.Value, m.Version
	c.mark.Mark(clientNode, "read_resolved")
}

// Run registers the three copies and the client, then schedules the change at time 0 and the reload at
// cfg.ReadAtMs. The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	net.AddNode(leader, &replica{name: leader, net: net, followers: []string{follower2, follower3}, value: oldStop, version: firstVer})
	for _, name := range []string{follower2, follower3} {
		net.AddNode(name, &replica{name: name, net: net, value: oldStop, version: firstVer})
	}
	c := &client{net: net, mark: mark, cfg: cfg, out: out}
	net.AddNode(clientNode, c)
	clock.After(clientNode, 0, c.change)
	clock.After(clientNode, cfg.ReadAtMs, c.reload)
	return out
}

// Scenario runs one config in a simulated world with these faults.
func Scenario(seed uint64, cfg Config, faults []sim.Fault, runUntil int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntil)
	return out, w
}
