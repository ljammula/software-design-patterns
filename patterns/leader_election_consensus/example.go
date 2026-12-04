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

// Recorder records a result the diagram can show.
type Recorder interface {
	Result(node, name, data string)
}

// Draw returns a number from lo to hi inclusive from the named random stream.
type Draw func(stream string, lo, hi int64) int64

// The five nodes and the two clients.
var (
	nodeNames   = []string{"n1", "n2", "n3", "n4", "n5"}
	clientNames = []string{"client-a", "client-b"}
	clientWants = []string{"red", "blue"}
)

// Timing, in virtual ms.
const (
	heartbeatMs  = 30  // a leader sends its log this often
	electionLoMs = 150 // a node that hears no leader for a time drawn from this range acts
	electionHiMs = 300
	aliveMs      = 100 // without terms, a node counts as alive if it answered within this time
	retryMs      = 100 // a client asks again this often until its value is committed
	maxTries     = 10
	runUntilMs   = 1800
)

// Config selects the design. Off is a node that hears no leader and names itself leader, and a leader that
// commits a value once every node it hears from has stored it. On is terms, majority votes and commit by
// majority.
type Config struct{ Consensus bool }

// Plan is when each client first sends its value.
type Plan struct{ WriteAt []int64 }

// Commit is a leader declaring that a slot of the log holds a value for good.
type Commit struct {
	Slot  int64
	Value string
	By    string
	At    int64
}

// Ack is a client being told its value is committed.
type Ack struct {
	Client string
	Value  string
	Slot   int64
}

// Outcome is what the run produced. It fills in as the simulation runs.
type Outcome struct {
	Commits    []Commit
	Acks       []Ack
	Attempted  int64
	NoLeaderMs int64 // virtual ms during which no leader could reach a majority of the nodes

	leaders  []string // nodes holding the leader role
	reaching []string // leaders that have heard from a majority lately
	gapStart int64
	marked   map[string]bool
}

// setLeader records that a node took or gave up the leader role.
func (o *Outcome) setLeader(name string, up bool) { o.leaders = toggle(o.leaders, name, up) }

// setReach records whether a leader has heard from a majority of the nodes lately, and keeps the time in
// which no leader has. A leader cut off with a minority does not count.
func (o *Outcome) setReach(name string, up bool, now int64) {
	before := len(o.reaching)
	o.reaching = toggle(o.reaching, name, up)
	switch {
	case before == 0 && len(o.reaching) > 0:
		o.NoLeaderMs += now - o.gapStart
	case before > 0 && len(o.reaching) == 0:
		o.gapStart = now
	}
}

// toggle adds or removes a name, leaving the list as it is when the name is already in the wanted state.
func toggle(list []string, name string, want bool) []string {
	i := slices.Index(list, name)
	switch {
	case want && i < 0:
		return append(list, name)
	case !want && i >= 0:
		return slices.Delete(list, i, i+1)
	}
	return list
}

// Finish closes the time with no leader that reaches a majority at the end of the run.
func (o *Outcome) Finish(now int64) {
	if len(o.reaching) == 0 {
		o.NoLeaderMs += now - o.gapStart
		o.gapStart = now
	}
}

// first is true the first time it is asked about a tag, so a stage is marked once per run.
func (o *Outcome) first(tag string) bool {
	if o.marked[tag] {
		return false
	}
	o.marked[tag] = true
	return true
}

// entry is one log slot: the term of the leader that wrote it and the value. A no-op has an empty value.
type entry struct {
	Term  int64
	Value string
}

type voteReq struct {
	Term      int64
	Candidate string
	LastIndex int64
	LastTerm  int64
}

type voteResp struct {
	Term    int64
	Granted bool
}

type appendReq struct {
	Term   int64
	Leader string
	Log    []entry
}

type appendResp struct {
	Term  int64
	OK    bool
	Match int64 // how many entries of the leader's log the follower now holds
}

type request struct{ Value string }

type committed struct {
	Slot  int64
	Value string
}

// env is what every participant needs from the world.
type env struct {
	net   Net
	clock Clock
	mark  Marker
	rec   Recorder
	draw  Draw
}

// Run registers the five nodes and the two clients. Each node starts an election timer. The result fills
// in while the caller runs the clock.
func Run(e env, cfg Config, plan Plan) *Outcome {
	out := &Outcome{Attempted: int64(len(clientNames)), marked: map[string]bool{}}
	for _, name := range nodeNames {
		n := newNode(name, e, cfg, out)
		e.net.AddNode(name, n)
		n.resetTimer()
	}
	for i, name := range clientNames {
		c := &client{env: e, name: name, value: clientWants[i], out: out}
		e.net.AddNode(name, c)
		e.clock.After(name, plan.WriteAt[i], c.send)
	}
	return out
}
