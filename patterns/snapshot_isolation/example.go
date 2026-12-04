package main

import (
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

// Node names and stock keys.
const (
	dbNode      = "db"
	auditorNode = "auditor"
	moverNode   = "mover"

	northShop = "north"
	southShop = "south"

	startNorth = 60
	startSouth = 40
)

// Config chooses what a read sees. Without snapshots a read sees the latest committed value and the
// database keeps one value per shop. With them the database keeps versions and a count reads the versions
// that were committed when it began.
type Config struct{ Snapshots bool }

// Move shifts N tins from one shop to the other at time At.
type Move struct {
	At       int64
	From, To string
	N        int64
}

// Plan is the work a case runs: when the auditor starts each count and what the mover does.
type Plan struct {
	CountAt []int64
	Moves   []Move
}

// Count is what one stock count read. Done is false until both reads have returned.
type Count struct {
	North, South int64
	Done         bool
}

// Pair is the stock of the two shops at one moment.
type Pair struct{ North, South int64 }

// Pair is what the count read from the two shops.
func (c Count) Pair() Pair { return Pair{North: c.North, South: c.South} }

// Total is the number of tins the count found.
func (c Count) Total() int64 { return c.North + c.South }

// Outcome is what the run produced. It fills in as the simulation runs.
type Outcome struct {
	Counts       []Count
	Pairs        []Pair // the stock of both shops after every commit, starting with the initial stock
	PeakVersions int64  // most versions the database held at once, measured before it cleared what it could
	Collected    int64  // versions the database cleared because no count could still read them
}

type readReq struct {
	Count int64
	Shop  string
	Snap  int64 // 0 on a count's first read; with snapshots, the commit number the count reads from after that
}

type readResp struct {
	Count int64
	Shop  string
	Stock int64
	Snap  int64
}

type countDone struct{ Count int64 }

type moveReq struct {
	From, To string
	N        int64
}

// Run registers the database, the auditor and the mover and schedules their work. The result fills
// in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config, plan Plan) *Outcome {
	out := &Outcome{Counts: make([]Count, len(plan.CountAt)), Pairs: []Pair{{startNorth, startSouth}}}
	net.AddNode(dbNode, newStore(net, mark, cfg, out))
	a := &auditor{net: net, mark: mark, cfg: cfg, out: out, north: make([]int64, len(plan.CountAt))}
	net.AddNode(auditorNode, a)
	for i, at := range plan.CountAt {
		n := int64(i + 1)
		clock.After(auditorNode, at, func() { a.start(n) })
	}
	net.AddNode(moverNode, &sink{})
	for _, m := range plan.Moves {
		clock.After(moverNode, m.At, func() { net.Send(moverNode, dbNode, moveReq{From: m.From, To: m.To, N: m.N}) })
	}
	return out
}

// sink is the mover's inbox: it never receives anything.
type sink struct{}

func (*sink) Receive(string, any) {}
