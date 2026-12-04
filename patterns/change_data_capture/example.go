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

// Update is one price change a clerk makes: when the clerk acts and the new price. Clerk i is the node clerk<i>.
type Update struct {
	At    int64
	Price int64
}

// Config is one run. Without the log, each clerk writes the database and the cache itself. With it, clerks
// write only the database, and the cache reads the database's change log.
type Config struct {
	Log     bool
	Updates []Update
}

// Outcome is what the run came to. It fills in as the simulation runs.
type Outcome struct {
	DBValue        int64 // the price the database holds
	CacheValue     int64 // the price the cache holds
	CacheApplied   int   // price changes the cache took, from clerks or from the log
	CacheChangedAt int64 // when the cache last took a price change, 0 when it never did
	Settled        bool  // the run reached its end, when the two prices are compared
}

// Agrees is true when the cache holds the database's price at the end of the run.
func (o Outcome) Agrees() bool { return o.Settled && o.CacheValue == o.DBValue }

const (
	dbNode     = "database"
	cacheNode  = "cache"
	startPrice = 12
	pollMs     = 50  // how often the cache asks the log for new changes
	settleMs   = 400 // when the run ends and the prices are compared
)

type dbWrite struct{ Price int64 }

type cacheSet struct{ Price int64 }

type pull struct{ After int }

// change is one entry of the database's change log: its position in commit order and the new price.
type change struct {
	Seq   int
	Price int64
}

type changes struct{ Events []change }

// database applies each write as it arrives and appends it to its change log in that same order.
type database struct {
	net   Net
	mark  Marker
	out   *Outcome
	log   []change
	stage bool
}

func (d *database) Receive(from string, msg any) {
	switch m := msg.(type) {
	case dbWrite:
		d.out.DBValue = m.Price
		d.log = append(d.log, change{Seq: len(d.log) + 1, Price: m.Price})
		if !d.stage {
			d.stage = true
			d.mark.Mark(dbNode, "db_commit")
		}
	case pull:
		d.net.Send(dbNode, from, changes{Events: append([]change(nil), d.log[min(m.After, len(d.log)):]...)})
	}
}

// cache holds a price. With the log it asks the database for the changes after the last one it applied and takes
// only the next one in line, so it applies changes in commit order, once each.
type cache struct {
	net     Net
	clock   Clock
	mark    Marker
	out     *Outcome
	applied int
	stage   bool
}

func (c *cache) set(price int64) {
	c.out.CacheChangedAt = c.clock.Now()
	c.out.CacheValue = price
	c.out.CacheApplied++
	if !c.stage {
		c.stage = true
		c.mark.Mark(cacheNode, "cache_update")
	}
}

func (c *cache) poll() {
	if c.out.Settled {
		return
	}
	c.net.Send(cacheNode, dbNode, pull{After: c.applied})
	c.clock.After(cacheNode, pollMs, c.poll)
}

func (c *cache) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case cacheSet:
		c.set(m.Price)
	case changes:
		for _, e := range m.Events {
			if e.Seq == c.applied+1 {
				c.applied++
				c.set(e.Price)
			}
		}
	}
}

// once is true the first time it is asked, so a stage is marked once however many clerks reach it.
type once struct{ done bool }

func (o *once) first() bool {
	if o.done {
		return false
	}
	o.done = true
	return true
}

// clerk changes the price once.
type clerk struct {
	name  string
	net   Net
	mark  Marker
	cfg   Config
	u     Update
	first *once
}

func (c *clerk) Receive(string, any) {}

func (c *clerk) act() {
	if c.first.first() {
		c.mark.Mark(c.name, "write")
	}
	c.net.Send(c.name, dbNode, dbWrite{Price: c.u.Price})
	if !c.cfg.Log {
		c.net.Send(c.name, cacheNode, cacheSet{Price: c.u.Price})
	}
}

// Run registers the clerks, the database and the cache and schedules every update. The result fills in while the
// caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{DBValue: startPrice, CacheValue: startPrice}
	net.AddNode(dbNode, &database{net: net, mark: mark, out: out})
	c := &cache{net: net, clock: clock, mark: mark, out: out}
	net.AddNode(cacheNode, c)
	first := &once{}
	for i, u := range cfg.Updates {
		name := "clerk" + strconv.Itoa(i+1)
		k := &clerk{name: name, net: net, mark: mark, cfg: cfg, u: u, first: first}
		net.AddNode(name, k)
		clock.After(name, u.At, k.act)
	}
	if cfg.Log {
		clock.After(cacheNode, 0, c.poll)
	}
	clock.After(cacheNode, settleMs, func() {
		out.Settled = true
		mark.Mark(cacheNode, "settled")
	})
	return out
}

const runUntilMs = settleMs + 50

// Scenario runs one config in a simulated world with the given options.
func Scenario(seed uint64, cfg Config, opts sim.Options) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, opts)
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}
