package main

import "github.com/ljammula/software-design-patterns/sim"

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

// Bug names the mistake in the first release of the store.
type Bug int

// The bugs the first release can carry.
const (
	BugNone       Bug = iota // the release is correct
	BugSkipsDraw             // a draw of 100 litres or more is dropped as sensor noise
	BugHalfRefill            // a refill of 100 litres or more is counted at half its size
)

// Config describes one run: whether the store keeps the moves, the bug in the first release, the moves
// the valve sensor reports (litres, positive refills, negative draws) and when the fixed release deploys.
type Config struct {
	Keep     bool
	Bug      Bug
	Moves    []int64
	DeployAt int64
}

// Outcome is what the reader saw and what the store was asked to do. It fills in as the simulation runs.
type Outcome struct {
	ReadDone  bool
	Level     int64
	Records   int64   // what the store holds: one level, or one record per move
	Delivered []int64 // the moves in the order the store received them, kept by the harness only
}

const (
	startLevel  = 500
	capacity    = 1000
	moveEveryMs = 20
	bigLitres   = 100
	readAtMs    = 400
)

type moveMsg struct{ Litres int64 }

type deployMsg struct{}

type queryMsg struct{}

type levelMsg struct{ Litres int64 }

// apply is one step of the fold: the level after one move, under the rules of a release.
func apply(bug Bug, level, move int64) int64 {
	switch {
	case bug == BugSkipsDraw && move <= -bigLitres:
		return level
	case bug == BugHalfRefill && move >= bigLitres:
		move /= 2
	}
	return max(min(level+move, capacity), 0)
}

// Fold is the level after every move in order, from the starting level.
func Fold(bug Bug, moves []int64) int64 {
	level := int64(startLevel)
	for _, m := range moves {
		level = apply(bug, level, m)
	}
	return level
}

// store holds the tank level. With keep set it also appends every move to a log and rebuilds the
// level from the log when a fixed release deploys.
type store struct {
	net     Net
	mark    Marker
	keep    bool
	bug     Bug
	level   int64
	log     []int64
	out     *Outcome
	started bool
}

func (s *store) Receive(from string, msg any) {
	switch m := msg.(type) {
	case moveMsg:
		s.onMove(m.Litres)
	case deployMsg:
		s.onDeploy()
	case queryMsg:
		s.net.Send("store", from, levelMsg{Litres: s.level})
	}
}

func (s *store) onMove(litres int64) {
	if !s.started {
		s.started = true
		s.mark.Mark("store", "moves")
	}
	s.out.Delivered = append(s.out.Delivered, litres)
	s.level = apply(s.bug, s.level, litres)
	if s.keep {
		s.log = append(s.log, litres)
		s.out.Records = int64(len(s.log))
	}
}

// onDeploy switches to the fixed release. The kept moves, when there are any, are folded again.
func (s *store) onDeploy() {
	s.bug = BugNone
	if s.keep {
		s.level = Fold(BugNone, s.log)
	}
	s.mark.Mark("store", "fix_deployed")
}

// sensor reports the moves, one every 20 ms.
type sensor struct{}

func (sensor) Receive(string, any) {}

// reader asks the store for the level and records the answer.
type reader struct {
	mark Marker
	out  *Outcome
}

func (r *reader) Receive(_ string, msg any) {
	if m, ok := msg.(levelMsg); ok {
		r.out.ReadDone, r.out.Level = true, m.Litres
		r.mark.Mark("reader", "level_read")
	}
}

// operator deploys the fixed release.
type operator struct{}

func (operator) Receive(string, any) {}

// Run registers the store and its clients and schedules the moves, the deploy and the read.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{Records: 1}
	net.AddNode("store", &store{net: net, mark: mark, keep: cfg.Keep, bug: cfg.Bug, level: startLevel, out: out})
	net.AddNode("sensor", sensor{})
	net.AddNode("operator", operator{})
	net.AddNode("reader", &reader{mark: mark, out: out})
	for i, m := range cfg.Moves {
		litres := m
		clock.After("sensor", int64(i+1)*moveEveryMs, func() { net.Send("sensor", "store", moveMsg{Litres: litres}) })
	}
	clock.After("operator", cfg.DeployAt, func() { net.Send("operator", "store", deployMsg{}) })
	clock.After("reader", readAtMs, func() { net.Send("reader", "store", queryMsg{}) })
	return out
}
