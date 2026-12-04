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
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Durable gives a copy of the pages that would survive a power cut now.
type Durable interface {
	Durable() map[int64][]byte
}

// Counters reads the harness's integer counters, such as disk_bytes_written.
type Counters interface {
	Get(name string) int64
}

// Config chooses whether the store keeps a write-ahead log, and which keys the client sends, in order.
type Config struct {
	Log  bool
	Keys []int64
}

// Outcome is what the client was told and what a fresh recovery found on the disk. It fills in as the simulation runs.
type Outcome struct {
	Acked        []int64 // keys the client got an acknowledgement for
	Audited      bool    // the closing recovery ran
	Found        int     // acknowledged keys a lookup finds after recovery
	Orphans      int64   // pages on disk that no parent points to
	Damaged      int64   // pages a lookup reaches that are missing or fail their checksum
	BytesWritten int64   // disk bytes written before the closing recovery
	Syncs        int64
}

const (
	dbNode       = "db"
	clientNode   = "client"
	firstPutMs   = 5
	putGapMs     = 4
	auditAfterMs = 600
)

type put struct{ Key int64 }

type putAck struct{ Key int64 }

// server is the database node: it holds a store and turns each put into page writes.
type server struct {
	net   Net
	store *store
}

func (s *server) Receive(from string, msg any) {
	p, ok := msg.(put)
	if !ok || s.store.t == nil || s.store.broken {
		return
	}
	if err := s.store.put(p.Key); err != nil {
		return // the disk crashed: no acknowledgement
	}
	s.net.Send(dbNode, from, putAck{Key: p.Key})
}

// Restart runs recovery after a crash, with the memory the crash cleared.
func (s *server) Restart() {
	s.store.t = nil
	_ = s.store.open() // a crash during recovery ends this attempt; the next restart tries again
}

// client sends its keys one at a time and records the acknowledgements.
type client struct {
	out *Outcome
}

func (c *client) Receive(_ string, msg any) {
	if a, ok := msg.(putAck); ok {
		c.out.Acked = append(c.out.Acked, a.Key)
	}
}

// Run registers the database and the client, sends one put every few ms, and at the end audits the disk.
func Run(net Net, clock Clock, mark Marker, disk Disk, counters Counters, snap Durable, cfg Config) *Outcome {
	out := &Outcome{}
	srv := &server{net: net, store: &store{disk: disk, mark: mark, useLog: cfg.Log}}
	net.AddNode(dbNode, srv)
	net.AddNode(clientNode, &client{out: out})
	clock.After(dbNode, 0, srv.Restart)
	for i, k := range cfg.Keys {
		key := k
		clock.After(clientNode, firstPutMs+int64(i)*putGapMs, func() {
			mark.Mark(clientNode, "put")
			net.Send(clientNode, dbNode, put{Key: key})
		})
	}
	clock.After(clientNode, auditAfterMs, func() { audit(cfg.Log, snap, counters, out) })
	return out
}

// Correct is the one invariant: after recovery every acknowledged key reads back and every page that
// is on the disk is reachable from the root. An audit that did not run proves nothing, so it fails.
func Correct(o Outcome) bool {
	return o.Audited && o.Found == len(o.Acked) && o.Orphans == 0 && o.Damaged == 0
}

// Keys draws n distinct keys from 1 to 200 using the world's workload stream.
func Keys(r *sim.Rand, n int) []int64 {
	all := make([]int64, 200)
	for i := range all {
		all[i] = int64(i + 1)
	}
	r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	return all[:n]
}

// Scenario runs one config in a simulated world. The database crashes at each listed disk-operation
// count; torn makes the last unsynced page that survives a crash a half-written one.
func Scenario(seed uint64, cfg Config, crashAt []int64, torn bool) (*Outcome, *sim.World) {
	var faults []sim.Fault
	for _, n := range crashAt {
		faults = append(faults, sim.CrashAfter(dbNode, n))
	}
	w := sim.NewWorld(seed, sim.Options{Faults: faults, TornPages: torn})
	out := Run(w, w, w.Log, w.Disk(dbNode), w.Metrics, w.Disk(dbNode), cfg)
	w.Run(runUntilMs)
	return out, w
}

const runUntilMs = 1000
