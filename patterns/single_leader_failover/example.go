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

// Node names. The main desk starts as leader; east and west copy its jobs.
const (
	mainDesk    = "main"
	eastDesk    = "east"
	westDesk    = "west"
	managerNode = "manager"
	clientNode  = "client"
)

// Timing, in virtual ms.
const (
	heartbeatMs = 20  // the leader tells the manager it is alive this often
	tickMs      = 10  // the manager looks for silence this often
	silenceMs   = 45  // silence longer than this makes the manager give the leader up
	verifyAtMs  = 300 // the client asks the leader in force which jobs it holds
	runUntilMs  = 400
)

// Config selects the two safeguards. Both off is a plain asynchronous leader with a naive promotion.
type Config struct {
	// AckAfterFollower makes the leader answer the client only after one follower holds the job.
	AckAfterFollower bool
	// PromoteLongest makes the manager wait for both followers and promote the one with the most jobs.
	// Off, it promotes the first follower to answer.
	PromoteLongest bool
}

// Outcome is what the client saw. It fills in as the simulation runs.
type Outcome struct {
	Attempted int64
	Acked     []int64 // sequence numbers of the jobs the client was told were stored, in order
	AckWaitMs int64   // sum over acknowledged jobs of the ms from send to acknowledgement
	Leader    string  // the desk the client last heard named leader
	Checked   bool    // the client got the leader's list of jobs
	Lost      []int64 // acknowledged jobs missing from that list
}

type writeReq struct {
	Seq   int64
	Value string
}

type writeAck struct{ Seq int64 }

type replicate struct {
	Epoch int64
	Seq   int64
	Value string
}

type replicaAck struct {
	Epoch int64
	Seq   int64
}

type heartbeat struct{}

type logQuery struct{}

type logReport struct{ Len int64 }

type announce struct {
	Epoch  int64
	Leader string
}

type readLog struct{}

type logIs struct{ Values []string }

func jobName(seq int64) string { return "job-" + strconv.FormatInt(seq, 10) }

// followers are the two desks that copy the leader's jobs.
var followers = []string{eastDesk, westDesk}

// Run registers the three desks, the manager and the client. The client sends one job at each time in
// writeAt. The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config, writeAt []int64) *Outcome {
	out := &Outcome{Attempted: int64(len(writeAt)), Leader: mainDesk}
	for _, name := range []string{mainDesk, eastDesk, westDesk} {
		d := &desk{name: name, net: net, cfg: cfg, epoch: 1, leader: name == mainDesk,
			later: map[int64]string{}, waiting: map[int64]waiter{}}
		net.AddNode(name, d)
	}
	clock.After(mainDesk, 0, func() { beat(net, clock, mainDesk) })
	m := &manager{net: net, clock: clock, mark: mark, cfg: cfg}
	net.AddNode(managerNode, m)
	clock.After(managerNode, tickMs, m.tick)
	c := &client{net: net, clock: clock, mark: mark, out: out, sentAt: map[int64]int64{}}
	net.AddNode(clientNode, c)
	for i, at := range writeAt {
		seq := int64(i + 1)
		clock.After(clientNode, at, func() { c.write(seq) })
	}
	clock.After(clientNode, verifyAtMs, c.ask)
	return out
}

// beat sends the leader's heartbeat to the manager and schedules the next one.
func beat(net Net, clock Clock, name string) {
	net.Send(name, managerNode, heartbeat{})
	clock.After(name, heartbeatMs, func() { beat(net, clock, name) })
}
