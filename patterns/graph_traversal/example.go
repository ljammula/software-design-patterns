package main

import (
	"errors"
	"slices"
	"sort"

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

// Disk is the page store the server keeps its records on.
type Disk interface {
	Write(page int64, data []byte) error
	Read(page int64) ([]byte, bool, error)
	Sync() error
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Config is one question: every node within Depth references of Start. With Traversal set, the client
// sends one query and the server walks the references; otherwise the client asks the server for one
// record at a time and follows the references itself.
type Config struct {
	Traversal bool
	Graph     Graph
	Start     int
	Depth     int
}

// Outcome is what the question cost. It fills in as the simulation runs.
type Outcome struct {
	Done        bool
	Result      []int
	DoneAt      int64 // virtual ms at which the client had the answer
	RoundTrips  int   // requests the client sent
	ServerReads int   // records the server read from disk
	LongestMs   int64 // the longest time the server spent on one request
	Wrong       int   // 1 when the result differs from the true set
	Err         error // a record that could not be read or decoded
}

var errBadQuestion = errors.New("graph_traversal: the question needs a depth of at least 1 and a " +
	"start inside the graph")

const (
	clientName = "client"
	serverName = "server"
	readMs     = 1 // virtual ms the server spends reading one record
)

type lookupReq struct{ Node int }

type lookupResp struct {
	Node int
	Refs []int
}

type walkReq struct{ Start, Depth int }

type walkResp struct{ Nodes []int }

// server answers lookups and walks. It does one thing at a time: a request that arrives while it is busy
// waits, and its reply leaves when the server has finished reading.
type server struct {
	net       Net
	clock     Clock
	disk      Disk
	mark      Marker
	out       *Outcome
	busyUntil int64
	walked    bool
}

func (s *server) readRecord(node int) []int {
	s.out.ServerReads++
	raw, _, err := s.disk.Read(int64(node))
	if err == nil {
		var refs []int
		if refs, err = decodeRecord(raw); err == nil {
			return refs
		}
	}
	s.out.Err = err
	return nil
}

// walk reads the record of each node it reaches within depth-1 references of start, the start included, and returns
// the nodes within depth references; the last level is named by its parent's record and never read itself.
func (s *server) walk(start, depth int) ([]int, int) {
	seen := map[int]bool{start: true}
	var found []int
	frontier, reads := []int{start}, 0
	for d := 0; d < depth; d++ {
		var next []int
		for _, n := range frontier {
			reads++
			for _, ref := range s.readRecord(n) {
				if !seen[ref] {
					seen[ref] = true
					found = append(found, ref)
					next = append(next, ref)
				}
			}
		}
		frontier = next
	}
	sort.Ints(found)
	return found, reads
}

func (s *server) Receive(from string, msg any) {
	switch m := msg.(type) {
	case lookupReq:
		refs := s.readRecord(m.Node)
		s.reply(from, 1, lookupResp{Node: m.Node, Refs: refs})
	case walkReq:
		if !s.walked {
			s.walked = true
			s.mark.Mark(serverName, "server_walk")
		}
		nodes, reads := s.walk(m.Start, m.Depth)
		s.reply(from, reads, walkResp{Nodes: nodes})
	}
}

// reply sends msg once the server has spent readMs on each of the reads and any earlier request is done.
func (s *server) reply(to string, reads int, msg any) {
	now := s.clock.Now()
	spent := int64(reads) * readMs
	done := max(now, s.busyUntil) + spent
	s.busyUntil = done
	s.out.LongestMs = max(s.out.LongestMs, spent)
	s.clock.After(serverName, done-now, func() { s.net.Send(serverName, to, msg) })
}

// step is a node the client still has to look up, and how many references from the start it is.
type step struct{ node, depth int }

// client asks the questions and gathers the answer.
type client struct {
	net     Net
	clock   Clock
	mark    Marker
	cfg     Config
	out     *Outcome
	queue   []step
	current step
	seen    map[int]bool
	found   []int
}

func (c *client) begin() {
	c.seen = map[int]bool{c.cfg.Start: true}
	if c.cfg.Traversal {
		c.mark.Mark(clientName, "query_sent")
		c.send(walkReq{Start: c.cfg.Start, Depth: c.cfg.Depth})
		return
	}
	c.queue = []step{{c.cfg.Start, 0}}
	c.lookupNext()
}

func (c *client) send(msg any) {
	c.out.RoundTrips++
	c.net.Send(clientName, serverName, msg)
}

// lookupNext asks for the next node whose references are still needed, or finishes when none is left.
func (c *client) lookupNext() {
	if len(c.queue) == 0 {
		c.finish(c.found)
		return
	}
	c.current, c.queue = c.queue[0], c.queue[1:]
	if c.out.RoundTrips == 0 {
		c.mark.Mark(clientName, "hop_lookup")
	}
	c.send(lookupReq{Node: c.current.node})
}

func (c *client) Receive(from string, msg any) {
	switch m := msg.(type) {
	case lookupResp:
		for _, ref := range m.Refs {
			if c.seen[ref] {
				continue
			}
			c.seen[ref] = true
			c.found = append(c.found, ref)
			if c.current.depth+1 < c.cfg.Depth {
				c.queue = append(c.queue, step{ref, c.current.depth + 1})
			}
		}
		c.lookupNext()
	case walkResp:
		c.finish(m.Nodes)
	}
}

func (c *client) finish(found []int) {
	c.out.Result = slices.Clone(found)
	sort.Ints(c.out.Result)
	c.out.Done, c.out.DoneAt = true, c.clock.Now()
	if !slices.Equal(c.out.Result, Reach(c.cfg.Graph, c.cfg.Start, c.cfg.Depth)) {
		c.out.Wrong = 1
	}
	c.mark.Mark(clientName, "answer_ready")
}

// Run loads the graph onto the server's disk, registers the two nodes and schedules the question at
// time 0. The outcome fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, disk Disk, cfg Config) (*Outcome, error) {
	out := &Outcome{}
	if cfg.Depth < 1 || cfg.Start < 0 || cfg.Start >= len(cfg.Graph.Refs) {
		return out, errBadQuestion
	}
	if err := Load(disk, cfg.Graph); err != nil {
		return out, err
	}
	net.AddNode(serverName, &server{net: net, clock: clock, disk: disk, mark: mark, out: out})
	c := &client{net: net, clock: clock, mark: mark, cfg: cfg, out: out}
	net.AddNode(clientName, c)
	clock.After(clientName, 0, c.begin)
	return out, nil
}
