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
	Now() int64
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Node names. The station writes to the leader, which copies each new total to the two followers.
const (
	stationNode = "station"
	readerNode  = "skier"
	leader      = "leader"
	follower2   = "r2"
	follower3   = "r3"
)

var copies = []string{leader, follower2, follower3}

// refreshes is how many times the reader refreshes the page.
const refreshes = 3

// Config says where each of the reader's refreshes first goes, when they happen, and whether the reader keeps
// the highest version it has shown and refuses a lower one.
type Config struct {
	Targets [refreshes]string
	AtMs    [refreshes]int64
	Keep    bool
}

// Reading is one refresh: the answer it showed, and the copies whose lower answers it skipped first.
type Reading struct {
	Done    bool
	From    string
	Value   string
	Version int64
	Skipped []string
}

// Outcome is what the reader showed. It fills in as the simulation runs.
type Outcome struct {
	Readings [refreshes]Reading
}

const (
	oldTotal = "24 cm"
	newTotal = "31 cm"
	startVer = 1
)

type writeReq struct{ Value string }

type copyReq struct {
	Value   string
	Version int64
}

// readReq and readResp carry the index of the refresh they belong to, so a late answer is told apart.
type readReq struct{ Refresh int }

type readResp struct {
	Refresh int
	Value   string
	Version int64
}

// replica stores one copy of the snow total. Only the leader takes writes.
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
		for _, f := range r.followers {
			r.net.Send(r.name, f, copyReq{Value: r.value, Version: r.version})
		}
	case copyReq:
		if m.Version > r.version {
			r.value, r.version = m.Value, m.Version
		}
	case readReq:
		r.net.Send(r.name, from, readResp{Refresh: m.Refresh, Value: r.value, Version: r.version})
	}
}

// station posts the new total to the leader.
type station struct {
	net  Net
	mark Marker
}

func (s *station) post() {
	s.mark.Mark(stationNode, "write")
	s.net.Send(stationNode, leader, writeReq{Value: newTotal})
}

func (s *station) Receive(string, any) {}

// reader refreshes the page several times. With Keep it remembers the highest version shown and, when a copy answers with a lower
// one, asks the next copy it has not tried.
type reader struct {
	net   Net
	mark  Marker
	cfg   Config
	out   *Outcome
	seen  int64
	which int
	tried []string
	wait  bool
}

func (c *reader) begin(i int) func() {
	return func() {
		c.which, c.tried = i, nil
		c.mark.Mark(readerNode, "read")
		c.ask(c.cfg.Targets[i])
	}
}

func (c *reader) ask(to string) {
	c.tried = append(c.tried, to)
	c.wait = true
	c.net.Send(readerNode, to, readReq{Refresh: c.which})
}

func (c *reader) Receive(from string, msg any) {
	m, ok := msg.(readResp)
	if !ok || !c.wait || m.Refresh != c.which {
		return // not awaited, or the answer to an earlier refresh
	}
	c.wait = false
	if c.cfg.Keep && m.Version < c.seen {
		c.skip(from)
		return
	}
	r := &c.out.Readings[c.which]
	r.Done, r.From, r.Value, r.Version = true, from, m.Value, m.Version
	c.seen = max(c.seen, m.Version)
	c.mark.Mark(readerNode, "read_resolved")
}

// skip drops a lower answer and asks the next copy, in leader, r2, r3 order, that has not answered this reading.
func (c *reader) skip(from string) {
	r := &c.out.Readings[c.which]
	r.Skipped = append(r.Skipped, from)
	c.mark.Mark(readerNode, "read_skipped")
	for _, name := range copies {
		if !slices.Contains(c.tried, name) {
			c.ask(name)
			return
		}
	}
}

// Run registers the three copies, the station and the reader, then schedules the new total at time 0 and the
// refreshes at cfg.AtMs. The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	net.AddNode(leader, &replica{name: leader, net: net, followers: []string{follower2, follower3}, value: oldTotal, version: startVer})
	for _, name := range []string{follower2, follower3} {
		net.AddNode(name, &replica{name: name, net: net, value: oldTotal, version: startVer})
	}
	s := &station{net: net, mark: mark}
	net.AddNode(stationNode, s)
	clock.After(stationNode, 0, s.post)
	r := &reader{net: net, mark: mark, cfg: cfg, out: out}
	net.AddNode(readerNode, r)
	for i := range cfg.AtMs {
		clock.After(readerNode, cfg.AtMs[i], r.begin(i))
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
