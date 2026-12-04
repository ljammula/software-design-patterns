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

// Claim is one runner asking for one bib number at time At. Runner i of the config is the node runner<i+1>.
type Claim struct {
	At  int64
	Bib int
}

// Config is one run. Without the log, a runner reads a replica to see whether its bib is free and then asks the
// primary to record the claim. With it, every claim goes to a log that is split into partitions by bib number,
// and is decided in the order the claim lands in its partition.
type Config struct {
	Log    bool
	Claims []Claim
}

// Answer is what one runner was told.
type Answer struct {
	Runner  int
	Bib     int
	Granted bool
}

// Outcome is what the run came to. It fills in as the simulation runs.
type Outcome struct {
	Answers []Answer // in the order the runners received them
	DoneAt  int64    // when the last answer arrived
}

// Granted lists the answers that gave a bib to a runner.
func (o Outcome) Granted() []Answer {
	var got []Answer
	for _, a := range o.Answers {
		if a.Granted {
			got = append(got, a)
		}
	}
	return got
}

// DoublyGranted lists, in the order first granted, the bibs given to more than one runner.
func (o Outcome) DoublyGranted() []int {
	count := map[int]int{}
	var order []int
	for _, a := range o.Granted() {
		if count[a.Bib] == 0 {
			order = append(order, a.Bib)
		}
		count[a.Bib]++
	}
	var twice []int
	for _, bib := range order {
		if count[bib] > 1 {
			twice = append(twice, bib)
		}
	}
	return twice
}

const (
	replicaNode = "replica"
	primaryNode = "primary"
	logNode     = "log"
	partitions  = 3
)

func runnerName(i int) string { return "runner" + strconv.Itoa(i+1) }

type lookup struct{ Bib int }

type lookupResp struct {
	Bib  int
	Free bool
}

type claimReq struct {
	Runner int
	Bib    int
}

type claimResp struct {
	Bib       int
	Granted   bool
	Partition int // with a log: the partition the claim was appended to
	Offset    int // and its position there
}

type replicate struct{ Bib int }

// once is true the first time it is asked, so a stage is marked once.
type once struct{ done bool }

func (o *once) first() bool {
	if o.done {
		return false
	}
	o.done = true
	return true
}

// replica answers whether a bib is free, from the claims it has heard about.
type replica struct {
	net   Net
	mark  Marker
	taken map[int]bool
	stage *once
}

func (r *replica) Receive(from string, msg any) {
	switch m := msg.(type) {
	case lookup:
		if r.stage.first() {
			r.mark.Mark(replicaNode, "check")
		}
		r.net.Send(replicaNode, from, lookupResp{Bib: m.Bib, Free: !r.taken[m.Bib]})
	case replicate:
		r.taken[m.Bib] = true
	}
}

// primary records every claim it is sent and passes it on to the replica. It trusts the runner's earlier check.
type primary struct {
	net   Net
	mark  Marker
	stage *once
}

func (p *primary) Receive(from string, msg any) {
	if m, ok := msg.(claimReq); ok {
		if p.stage.first() {
			p.mark.Mark(primaryNode, "decide")
		}
		p.net.Send(primaryNode, from, claimResp{Bib: m.Bib, Granted: true})
		p.net.Send(primaryNode, replicaNode, replicate{Bib: m.Bib})
	}
}

// partitionLog appends each claim to the partition its bib number belongs to, then decides it: the first claim
// in a partition for a bib wins, and every later claim for that bib is refused.
type partitionLog struct {
	net   Net
	mark  Marker
	parts [partitions][]claimReq
	owner map[int]int
	stage *once
}

func (l *partitionLog) Receive(from string, msg any) {
	m, ok := msg.(claimReq)
	if !ok {
		return
	}
	if l.stage.first() {
		l.mark.Mark(logNode, "decide")
	}
	p := m.Bib % partitions
	offset := len(l.parts[p])
	l.parts[p] = append(l.parts[p], m)
	_, taken := l.owner[m.Bib]
	if !taken {
		l.owner[m.Bib] = m.Runner
	}
	l.net.Send(logNode, from, claimResp{Bib: m.Bib, Granted: !taken, Partition: p, Offset: offset})
}

// runner asks for one bib.
type runner struct {
	index  int
	name   string
	net    Net
	clock  Clock
	mark   Marker
	cfg    Config
	claim  Claim
	out    *Outcome
	claims *once
	reply  *once
}

func (r *runner) start() {
	if r.claims.first() {
		r.mark.Mark(r.name, "claim")
	}
	if r.cfg.Log {
		r.net.Send(r.name, logNode, claimReq{Runner: r.index, Bib: r.claim.Bib})
		return
	}
	r.net.Send(r.name, replicaNode, lookup{Bib: r.claim.Bib})
}

func (r *runner) answer(granted bool) {
	if r.reply.first() {
		r.mark.Mark(r.name, "reply")
	}
	r.out.Answers = append(r.out.Answers, Answer{Runner: r.index, Bib: r.claim.Bib, Granted: granted})
	r.out.DoneAt = r.clock.Now()
}

func (r *runner) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case lookupResp:
		if !m.Free {
			r.answer(false)
			return
		}
		r.net.Send(r.name, primaryNode, claimReq{Runner: r.index, Bib: r.claim.Bib})
	case claimResp:
		r.answer(m.Granted)
	}
}

// Run registers the runners and the nodes they talk to and schedules every claim. The result fills in while the
// caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	net.AddNode(replicaNode, &replica{net: net, mark: mark, taken: map[int]bool{}, stage: &once{}})
	net.AddNode(primaryNode, &primary{net: net, mark: mark, stage: &once{}})
	net.AddNode(logNode, &partitionLog{net: net, mark: mark, owner: map[int]int{}, stage: &once{}})
	claims, reply := &once{}, &once{}
	for i, c := range cfg.Claims {
		r := &runner{index: i, name: runnerName(i), net: net, clock: clock, mark: mark, cfg: cfg, claim: c, out: out, claims: claims, reply: reply}
		net.AddNode(r.name, r)
		clock.After(r.name, c.At, r.start)
	}
	return out
}

const runUntilMs = 1200

// Scenario runs one config in a simulated world with the given options.
func Scenario(seed uint64, cfg Config, opts sim.Options) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, opts)
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}
