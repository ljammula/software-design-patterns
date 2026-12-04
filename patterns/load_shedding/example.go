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

// Config is one run. The server answers one request at a time, ServiceMs each. A client that has not been
// answered DeadlineMs after it asked has given up, so a later answer is useless. Gaps[i] is the wait in ms
// before request i is sent. With Shed set the server turns a request away at once when Bound requests are
// already queued or in service; otherwise it queues every request.
type Config struct {
	Shed       bool
	Bound      int
	ServiceMs  int64
	DeadlineMs int64
	Gaps       []int64
}

// Outcome is what the clients saw. It fills in as the simulation runs.
type Outcome struct {
	Sent      int
	InTime    int     // answered by the server within the deadline
	Late      int     // answered after the deadline
	Rejected  int     // turned away at once
	Latencies []int64 // ms from asking to the answer, for every request the server answered
}

// Answered is the number of requests the server worked on and answered.
func (o Outcome) Answered() int { return o.InTime + o.Late }

const (
	clientsNode = "clients"
	serverNode  = "server"
)

type request struct{ ID int }

type reply struct {
	ID   int
	Shed bool
}

// server queues requests and works on the oldest first, one at a time. A request stays in the queue until its
// answer is sent, so the queue length counts the one in service too.
type server struct {
	net     Net
	clock   Clock
	mark    Marker
	cfg     Config
	queue   []int
	busy    bool
	shedded bool
}

func (s *server) Receive(from string, msg any) {
	req, ok := msg.(request)
	if !ok {
		return
	}
	if s.cfg.Shed && len(s.queue) >= s.cfg.Bound {
		if !s.shedded {
			s.shedded = true
			s.mark.Mark(serverNode, "shed")
		}
		s.net.Send(serverNode, from, reply{ID: req.ID, Shed: true})
		return
	}
	s.queue = append(s.queue, req.ID)
	if !s.busy {
		s.serveOldest()
	}
}

func (s *server) serveOldest() {
	if len(s.queue) == 0 {
		s.busy = false
		return
	}
	s.busy = true
	id := s.queue[0]
	s.clock.After(serverNode, s.cfg.ServiceMs, func() {
		s.queue = s.queue[1:]
		s.net.Send(serverNode, clientsNode, reply{ID: id})
		s.serveOldest()
	})
}

// clients send the requests on schedule and sort each answer by how long it took.
type clients struct {
	net    Net
	clock  Clock
	mark   Marker
	cfg    Config
	out    *Outcome
	sentAt []int64
	late   bool
}

func (c *clients) send(id int) {
	if id == 0 {
		c.mark.Mark(clientsNode, "burst")
	}
	c.sentAt = append(c.sentAt, c.clock.Now())
	c.out.Sent++
	c.net.Send(clientsNode, serverNode, request{ID: id})
}

func (c *clients) Receive(_ string, msg any) {
	r, ok := msg.(reply)
	if !ok {
		return
	}
	switch took := c.clock.Now() - c.sentAt[r.ID]; {
	case r.Shed:
		c.out.Rejected++
	case took <= c.cfg.DeadlineMs:
		c.out.InTime++
		c.out.Latencies = append(c.out.Latencies, took)
	default:
		c.out.Late++
		c.out.Latencies = append(c.out.Latencies, took)
		if !c.late {
			c.late = true
			c.mark.Mark(clientsNode, "late_reply")
		}
	}
	if c.out.InTime+c.out.Late+c.out.Rejected == len(c.cfg.Gaps) {
		c.mark.Mark(clientsNode, "drained")
	}
}

// Run registers the server and the clients and schedules every request. The result fills in while the caller
// runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	net.AddNode(serverNode, &server{net: net, clock: clock, mark: mark, cfg: cfg})
	c := &clients{net: net, clock: clock, mark: mark, cfg: cfg, out: out}
	net.AddNode(clientsNode, c)
	at := int64(0)
	for i, gap := range cfg.Gaps {
		at += gap
		clock.After(clientsNode, at, func() { c.send(i) })
	}
	return out
}

// Scenario runs one config in a fresh world with no faults: the load is the only stress. The cap is the event
// cap, 0 for the world's default.
func Scenario(seed uint64, cfg Config, runUntilMs, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}
