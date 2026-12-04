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

// Recorder writes stage boundaries and notable events into the run's log for diagrams.
type Recorder interface {
	Mark(node, tag string)
	Result(node, name, data string)
}

// Read is one question put to the archive at At ms: it needs one collection. A scan reads the whole
// collection; otherwise it looks up one small record.
type Read struct {
	At         int64
	Collection int
	Scan       bool
}

// Config is one run. The archive has Collections collections of CollectionMB each, spread over Initial
// analysis machines. At ScaleAtMs, Added more machines are brought in. Without Shared, every collection lives
// on one machine's own disk, so a new machine must be sent its share before it can answer anything. With
// Shared, every collection lives in a shared store and each machine fetches what a read needs.
type Config struct {
	Shared      bool
	Initial     int
	Added       int
	Collections int
	ScaleAtMs   int64
	Reads       []Read
}

// Outcome is what the run came to. It fills in as the simulation runs.
type Outcome struct {
	Answered     int
	TotalReadMs  int64 // sum over answered reads of the time from asking to the answer
	BytesMovedMB int64 // collection data sent from one machine to another after the scale event
	ReadyMs      int64 // ms from the scale event until the added machines can answer for their whole share; -1 if never
}

const (
	collectionMB = 100
	netMBPerMs   = 2 // between machines and from the shared store
	diskMBPerMs  = 4 // a machine's own disk
	copyMs       = collectionMB / netMBPerMs
	bootMs       = 10 // an added machine takes this long to start
	cpuMs        = 2  // a machine's own work on any read
	diskScanMs   = collectionMB / diskMBPerMs
	storeFetchMs = 1                         // the shared store finds one small record
	storeScanMs  = collectionMB / netMBPerMs // the shared store sends a whole collection
)

const (
	clientsNode  = "clients"
	opsNode      = "ops"
	machinesNode = "analysers"
	storeNode    = "store"
	firstMachine = 1
	notReady     = -1
)

type readReq struct {
	ID      int
	Machine int
	Scan    bool
}

type fetchReq struct {
	ID      int
	Machine int
	Scan    bool
}

type fetchResp struct{ ID, Machine int }

type readResp struct{ ID, Machine int }

// move sends one collection from machine From to machine To; Order is its place in From's queue of copies.
type move struct{ Collection, From, To, Order int }

// owners is the placement: owner[c] is the machine whose disk holds collection c, from 1.
type owners []int

func initialOwners(collections, machines int) owners {
	o := make(owners, collections)
	for c := range o {
		o[c] = c%machines + 1
	}
	return o
}

// planMoves lists the copies that give each added machine its even share of the collections. Each added
// machine in turn takes the highest-numbered collection from the machine that holds the most above its own
// share. A donor sends its collections one after another.
func planMoves(collections, initial, added int) []move {
	machines := initial + added
	target := func(m int) int {
		n := collections / machines
		if m <= collections%machines {
			n++
		}
		return n
	}
	owner := initialOwners(collections, initial)
	held := make([]int, machines+1)
	for _, m := range owner {
		held[m]++
	}
	sent := make([]int, machines+1)
	var moves []move
	for to := initial + 1; to <= machines; to++ {
		for k := 0; k < target(to); k++ {
			from := fullestDonor(held, target, initial)
			c := lastOwnedBy(owner, from)
			owner[c] = to
			held[from]--
			held[to]++
			sent[from]++
			moves = append(moves, move{Collection: c, From: from, To: to, Order: sent[from]})
		}
	}
	return moves
}

// fullestDonor is the first of the first `initial` machines holding the most collections above its target.
func fullestDonor(held []int, target func(int) int, initial int) int {
	best := firstMachine
	for m := firstMachine; m <= initial; m++ {
		if held[m]-target(m) > held[best]-target(best) {
			best = m
		}
	}
	return best
}

func lastOwnedBy(owner owners, machine int) int {
	for c := len(owner) - 1; c >= 0; c-- {
		if owner[c] == machine {
			return c
		}
	}
	return -1
}

// machines answer reads. Without Shared a machine reads its own disk; with Shared it asks the store.
type machines struct {
	net   Net
	clock Clock
	cfg   Config
}

func (m *machines) Receive(_ string, msg any) {
	switch r := msg.(type) {
	case readReq:
		if m.cfg.Shared {
			m.clock.After(machinesNode, cpuMs, func() {
				m.net.Send(machinesNode, storeNode, fetchReq{ID: r.ID, Machine: r.Machine, Scan: r.Scan})
			})
			return
		}
		work := int64(cpuMs)
		if r.Scan {
			work += diskScanMs
		}
		m.clock.After(machinesNode, work, func() {
			m.net.Send(machinesNode, clientsNode, readResp{ID: r.ID, Machine: r.Machine})
		})
	case fetchResp:
		m.net.Send(machinesNode, clientsNode, readResp{ID: r.ID, Machine: r.Machine})
	}
}

// store is the shared object store: it holds every collection and answers any machine.
type store struct {
	net   Net
	clock Clock
}

func (s *store) Receive(_ string, msg any) {
	r, ok := msg.(fetchReq)
	if !ok {
		return
	}
	work := int64(storeFetchMs)
	if r.Scan {
		work = storeScanMs
	}
	s.clock.After(storeNode, work, func() { s.net.Send(storeNode, machinesNode, fetchResp{ID: r.ID, Machine: r.Machine}) })
}

// clients ask the questions and time the answers. Without Shared a read goes to the machine that owns its
// collection (the routing table is read at the moment of asking); with Shared it goes to the next machine
// in turn among those running.
type clients struct {
	net     Net
	clock   Clock
	rec     Recorder
	cfg     Config
	out     *Outcome
	owner   owners
	sentAt  []int64
	newSeen bool
}

func (c *clients) running() int {
	if c.cfg.Shared && c.clock.Now() >= c.cfg.ScaleAtMs+bootMs {
		return c.cfg.Initial + c.cfg.Added
	}
	return c.cfg.Initial
}

func (c *clients) send(i int) {
	r := c.cfg.Reads[i]
	machine := i%c.running() + 1
	if !c.cfg.Shared {
		machine = c.owner[r.Collection]
	}
	c.sentAt[i] = c.clock.Now()
	c.net.Send(clientsNode, machinesNode, readReq{ID: i, Machine: machine, Scan: r.Scan})
}

func (c *clients) Receive(_ string, msg any) {
	r, ok := msg.(readResp)
	if !ok {
		return
	}
	now := c.clock.Now()
	c.out.Answered++
	c.out.TotalReadMs += now - c.sentAt[r.ID]
	if c.out.Answered == len(c.cfg.Reads) {
		c.rec.Mark(clientsNode, "reads_done")
	}
}

// Run registers the nodes and schedules the scale event and every read. The result fills in while the caller
// runs the clock.
func Run(net Net, clock Clock, rec Recorder, cfg Config) *Outcome {
	out := &Outcome{ReadyMs: notReady}
	place := initialOwners(cfg.Collections, cfg.Initial)
	net.AddNode(machinesNode, &machines{net: net, clock: clock, cfg: cfg})
	net.AddNode(storeNode, &store{net: net, clock: clock})
	c := &clients{net: net, clock: clock, rec: rec, cfg: cfg, out: out, owner: place, sentAt: make([]int64, len(cfg.Reads))}
	net.AddNode(clientsNode, c)
	clock.After(opsNode, cfg.ScaleAtMs, func() { scaleOut(clock, rec, cfg, place, out) })
	for i, r := range cfg.Reads {
		clock.After(clientsNode, r.At, func() { c.send(i) })
	}
	return out
}

// scaleOut adds the machines. With Shared they are ready once started. Without it, each added machine is ready
// when the last collection of its share has been copied to it.
func scaleOut(clock Clock, rec Recorder, cfg Config, place owners, out *Outcome) {
	rec.Mark(opsNode, "scale_out")
	ready := func() {
		out.ReadyMs = clock.Now() - cfg.ScaleAtMs
		rec.Mark(machinesNode, "ready")
	}
	if cfg.Shared {
		clock.After(machinesNode, bootMs, ready)
		return
	}
	moves := planMoves(cfg.Collections, cfg.Initial, cfg.Added)
	left := len(moves)
	for _, m := range moves {
		clock.After(machinesNode, bootMs+int64(m.Order)*copyMs, func() {
			place[m.Collection] = m.To
			out.BytesMovedMB += collectionMB
			rec.Result(machinesNode, "copy done", "collection "+strconv.Itoa(m.Collection+1)+" from machine "+
				strconv.Itoa(m.From)+" to machine "+strconv.Itoa(m.To))
			if left--; left == 0 {
				ready()
			}
		})
	}
}

// Scenario runs one config in a fresh world with no faults: the workload and the scale event are the stress. The
// cap is the event cap, 0 for the world's default.
func Scenario(seed uint64, cfg Config, runUntilMs, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}
