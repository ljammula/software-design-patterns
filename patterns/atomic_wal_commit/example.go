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

// Disk is the board's disk: pages that survive a crash once synced.
type Disk interface {
	Write(page int64, data []byte) error
	Read(page int64) ([]byte, bool, error)
	Sync() error
}

// Durable gives a copy of the pages that would survive a power cut now, without an operation on the disk.
type Durable interface {
	Durable() map[int64][]byte
}

const (
	boardNode    = "board"
	deskNode     = "operator"
	firstSceneMs = 10
	sceneGapMs   = 30
)

// Config chooses how the board changes its three records. Without WAL it writes each to its page and
// syncs it before the next. With WAL it logs all three, syncs, writes one commit record, syncs, and only then
// touches the pages.
type Config struct{ WAL bool }

// Plan is the work of a run: how many scenes the operator sets, one every sceneGapMs.
type Plan struct{ Scenes int }

// Check is what the board's three records held when someone looked: right after a restart, or at the end.
type Check struct {
	Restart  bool     // true after a restart, false for the closing look
	State    [3]int64 // the scene each record holds
	MaxAcked int64    // the newest scene acknowledged before the look
	Redone   int      // updates recovery redid from the log
	Dropped  int      // unfinished updates recovery dropped
}

// Outcome is what the operator was told and what the disk held when looked at. It fills in as the simulation runs.
type Outcome struct {
	Acked   []int64 // scenes the operator got an acknowledgement for
	Checks  []Check
	Audited bool // the closing look ran
}

// Scene n is acknowledged once it is durable.
type (
	setScene struct{ N int64 }
	sceneAck struct{ N int64 }
)

func (o *Outcome) maxAcked() int64 {
	top := int64(0)
	for _, n := range o.Acked {
		top = max(top, n)
	}
	return top
}

// operator sends scene 1, 2, 3 ... one every sceneGapMs, without waiting for answers.
type operator struct{ out *Outcome }

func (c *operator) Receive(_ string, msg any) {
	if a, ok := msg.(sceneAck); ok {
		c.out.Acked = append(c.out.Acked, a.N)
	}
}

// Run registers the board and the operator and schedules the scenes and the closing look. The result fills
// in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, disk Disk, snap Durable, cfg Config, plan Plan) *Outcome {
	out := &Outcome{}
	b := &board{net: net, mark: mark, disk: disk, snap: snap, cfg: cfg, out: out, next: logBase}
	net.AddNode(boardNode, b)
	net.AddNode(deskNode, &operator{out: out})
	for i := 1; i <= plan.Scenes; i++ {
		n := int64(i)
		clock.After(deskNode, firstSceneMs+int64(i-1)*sceneGapMs, func() { net.Send(deskNode, boardNode, setScene{N: n}) })
	}
	closeAt := firstSceneMs + int64(plan.Scenes)*sceneGapMs + closeAfterMs
	clock.After(deskNode, closeAt, func() { b.closingLook() })
	return out
}

const (
	closeAfterMs      = 100
	runUntilMs        = 2000
	exampleScenes     = 3
	exampleCrashAfter = 14 // the board's 15th disk operation fails: the scene-3 update in place, or the commit sync of scene 2
)

// Scenario runs the example's three scenes with the example's crash.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: []sim.Fault{sim.CrashAfter(boardNode, exampleCrashAfter)}})
	out := Run(w, w, w.Log, w.Disk(boardNode), w.Disk(boardNode), cfg, Plan{Scenes: exampleScenes})
	w.Run(runUntilMs)
	return out, w
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Correct is the one invariant: whenever the records were looked at, they agree on one scene (an update is
// all visible or not at all) and that scene is not older than the newest one acknowledged. A run whose closing
// look never happened proves nothing, so it fails.
func Correct(o Outcome) bool {
	if !o.Audited {
		return false
	}
	for _, c := range o.Checks {
		if c.State[0] != c.State[1] || c.State[1] != c.State[2] || c.State[0] < c.MaxAcked {
			return false
		}
	}
	return true
}
