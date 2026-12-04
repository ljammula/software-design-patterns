package main

import (
	"crypto/sha256"
	"encoding/binary"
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

// Config is one workload: Requests page builds, each asking K lookups at once. A copy of a lookup
// lands on a stalling server with probability SlowPerThousand/1000; the lookups numbered in
// Stalled always stall on their first copy. With Hedge set, a lookup that is still waiting
// after the usual p95 gets a second copy on the other server.
type Config struct {
	Seed            uint64
	K               int
	Requests        int
	SlowPerThousand int64
	Stalled         []int64
	Hedge           bool
}

// Outcome is what the planner saw. It fills in as the simulation runs.
type Outcome struct {
	LatenciesMs []int64 // one per finished request: start to the last first-reply
	Calls       int64   // lookups sent to servers, copies included
	Hedges      int64   // second copies sent
}

// The model of one lookup: the network adds netLoMs..netHiMs each way (a fixed wireMs of the world's delay
// plus a hashed hold at the sender, see transitMs) and a healthy server needs normalLoMs..normalHiMs; a stalling one needs slowLoMs..slowHiMs.
const (
	netLoMs, netHiMs       = 1, 10
	wireMs                 = 1
	normalLoMs, normalHiMs = 10, 20
	slowLoMs, slowHiMs     = 300, 400
	spacingMs              = 10
	tailMs                 = 2000
	planner                = "planner"
	serverA                = "replica-a"
	serverB                = "replica-b"
	p95Percent             = 5
)

// UsualP95Ms is the 95th percentile of a lookup on a healthy server: the smallest delay that at
// most 5 lookups in 100 outlast. It counts every combination of the two network trips and the
// server's time, which are the planner's past measurements of an ordinary lookup.
func UsualP95Ms() int64 {
	var counts [2*netHiMs + normalHiMs + 1]int64
	total := int64(0)
	for out := int64(netLoMs); out <= netHiMs; out++ {
		for work := int64(normalLoMs); work <= normalHiMs; work++ {
			for back := int64(netLoMs); back <= netHiMs; back++ {
				counts[out+work+back]++
				total++
			}
		}
	}
	over := total
	for ms := int64(0); ms < int64(len(counts)); ms++ {
		over -= counts[ms]
		if over*100 <= p95Percent*total {
			return ms
		}
	}
	return int64(len(counts) - 1)
}

type callReq struct {
	ID   int64
	Copy int64
}

type callResp struct {
	ID   int64
	Copy int64
}

// workMs is how long the server takes for one copy of one lookup. It depends only on the seed, the
// lookup, the copy and whether the lookup is forced to stall, so the two arms meet the same stalls, and a second copy is independent of the first.
func workMs(seed uint64, id, copyNo, slowPerThousand int64, stalled bool) int64 {
	h, pick := mix(seed, id, copyNo, saltWork)
	if stalled || int64(h%1000) < slowPerThousand {
		return slowLoMs + int64(pick%uint64(slowHiMs-slowLoMs+1))
	}
	return normalLoMs + int64(pick%uint64(normalHiMs-normalLoMs+1))
}

// Salts tell the three hashed quantities of one copy apart.
const (
	saltWork = iota
	saltOut
	saltBack
)

// mix hashes a seed, a lookup, a copy and a quantity into two independent 64-bit values.
func mix(seed uint64, id, copyNo int64, salt uint64) (uint64, uint64) {
	var buf [32]byte
	binary.BigEndian.PutUint64(buf[0:], seed)
	binary.BigEndian.PutUint64(buf[8:], uint64(id))
	binary.BigEndian.PutUint64(buf[16:], uint64(copyNo))
	binary.BigEndian.PutUint64(buf[24:], salt)
	sum := sha256.Sum256(buf[:])
	return binary.BigEndian.Uint64(sum[:8]), binary.BigEndian.Uint64(sum[8:16])
}

// transitMs is how long one copy takes to cross the network in one direction: netLoMs..netHiMs, from a hash
// of the seed, the lookup, the copy and the direction. The world's own delay is a fixed wireMs, and the sender
// holds the message back for the rest, so both arms see the same delay for the same message.
func transitMs(seed uint64, id, copyNo int64, salt uint64) int64 {
	h, _ := mix(seed, id, copyNo, salt)
	return netLoMs + int64(h%uint64(netHiMs-netLoMs+1))
}

// server answers any lookup after its work time. It runs many lookups at once; none queue.
type server struct {
	name  string
	net   Net
	clock Clock
	cfg   Config
}

func (s *server) Receive(from string, msg any) {
	req, ok := msg.(callReq)
	if !ok {
		return
	}
	stalled := req.Copy == 0 && slices.Contains(s.cfg.Stalled, req.ID)
	ms := workMs(s.cfg.Seed, req.ID, req.Copy, s.cfg.SlowPerThousand, stalled)
	ms += transitMs(s.cfg.Seed, req.ID, req.Copy, saltBack) - wireMs
	s.clock.After(s.name, ms, func() { s.net.Send(s.name, from, callResp{ID: req.ID, Copy: req.Copy}) })
}

type request struct {
	start   int64
	waiting int
}

type lookup struct {
	req  *request
	done bool
}

// page is the planner: it builds pages by asking K lookups and waits for the first reply to each.
type page struct {
	net        Net
	clock      Clock
	mark       Marker
	cfg        Config
	hedgeAfter int64
	out        *Outcome
	lookups    []*lookup
	marked     map[string]bool
}

// first is true the first time it is asked about a tag, so each stage is marked once per run.
func (p *page) first(tag string) bool {
	if p.marked[tag] {
		return false
	}
	p.marked[tag] = true
	return true
}

func (p *page) build(n int) {
	r := &request{start: p.clock.Now(), waiting: p.cfg.K}
	if p.first("ask") {
		p.mark.Mark(planner, "ask")
	}
	for j := 0; j < p.cfg.K; j++ {
		id := int64(n*p.cfg.K + j)
		p.lookups[id] = &lookup{req: r}
		p.sendCopy(serverA, id, 0)
		p.out.Calls++
		if p.cfg.Hedge {
			p.clock.After(planner, p.hedgeAfter+1, func() { p.hedge(id) }) // still waiting after hedgeAfter ms
		}
	}
}

// sendCopy sends one copy of a lookup after its hashed share of the trip.
func (p *page) sendCopy(to string, id, copyNo int64) {
	hold := transitMs(p.cfg.Seed, id, copyNo, saltOut) - wireMs
	p.clock.After(planner, hold, func() { p.net.Send(planner, to, callReq{ID: id, Copy: copyNo}) })
}

// hedge sends the second copy of a lookup that has outlasted the usual p95, to the other server.
func (p *page) hedge(id int64) {
	if p.lookups[id].done {
		return
	}
	if p.first("hedge") {
		p.mark.Mark(planner, "hedge")
	}
	p.sendCopy(serverB, id, 1)
	p.out.Calls++
	p.out.Hedges++
}

func (p *page) Receive(_ string, msg any) {
	resp, ok := msg.(callResp)
	if !ok {
		return
	}
	l := p.lookups[resp.ID]
	if l.done {
		return // the other copy already answered
	}
	l.done = true
	l.req.waiting--
	if l.req.waiting == 0 {
		p.out.LatenciesMs = append(p.out.LatenciesMs, p.clock.Now()-l.req.start)
		if p.first("ready") {
			p.mark.Mark(planner, "ready")
		}
	}
}

// Run registers the planner and the two servers and schedules one page build every spacingMs.
// The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	p := &page{
		net: net, clock: clock, mark: mark, cfg: cfg, hedgeAfter: UsualP95Ms(), out: out,
		lookups: make([]*lookup, cfg.Requests*cfg.K), marked: map[string]bool{},
	}
	net.AddNode(planner, p)
	net.AddNode(serverA, &server{name: serverA, net: net, clock: clock, cfg: cfg})
	net.AddNode(serverB, &server{name: serverB, net: net, clock: clock, cfg: cfg})
	for n := 0; n < cfg.Requests; n++ {
		clock.After(planner, int64(n)*spacingMs, func() { p.build(n) })
	}
	return out
}

// HorizonMs is how long a world runs so that every lookup, even a stalled one, has answered.
func HorizonMs(cfg Config) int64 { return int64(cfg.Requests)*spacingMs + tailMs }

// Scenario runs one config in a simulated world whose own network delay is a fixed wireMs.
func Scenario(cfg Config) (*Outcome, *sim.World) { return scenarioCapped(cfg, 0) }

// scenarioCapped is Scenario with an event cap; 0 means the world's default.
func scenarioCapped(cfg Config, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(cfg.Seed, sim.Options{DelayLo: wireMs, DelayHi: wireMs, MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(HorizonMs(cfg))
	return out, w
}
