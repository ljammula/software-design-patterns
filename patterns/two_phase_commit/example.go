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

// Disk is one node's durable log: pages that survive a crash once synced.
type Disk interface {
	Write(page int64, data []byte) error
	Read(page int64) ([]byte, bool, error)
	Sync() error
}

// Disks gives each node its own disk.
type Disks struct{ Desk, Roads, Parks Disk }

const (
	deskNode  = "desk"
	roadsNode = "roads"
	parksNode = "parks"

	statePage    = 1   // the one page each node keeps its record in
	votePatience = 100 // ms the desk waits for votes before it decides to abort
	resendMs     = 50  // ms between repeats of a message that must get through
	runUntilMs   = 3000

	committed = "committed"
	aborted   = "aborted"
	prepared  = "prepared"
)

// officeNames are the two offices the desk needs, in a fixed order.
var officeNames = [2]string{roadsNode, parksNode}

func officeIndex(name string) int {
	if name == roadsNode {
		return 0
	}
	return 1
}

// Config chooses the protocol. Without TwoPhase the desk tells the roads office to commit, waits for its
// answer, then tells the parks office, and keeps no record. With it the desk collects votes, logs its
// decision, and only then tells the offices.
type Config struct{ TwoPhase bool }

// Outcome is what each office durably decided. It fills in as the simulation runs.
type Outcome struct {
	Final      [2]string // per office: committed, aborted, or "" while undecided
	PreparedAt [2]int64  // when the office durably promised to follow the desk, 0 if it never did
	DecidedAt  [2]int64  // when the office durably recorded the decision, 0 if it never did
}

// applied is true for an office that holds its permit.
func applied(state string) bool { return state == committed }

// Messages: plain data.
type (
	prepareMsg  struct{}
	voteMsg     struct{ Yes bool }
	decisionMsg struct{ Commit bool }
	ackMsg      struct{}
	inquireMsg  struct{}
	applyMsg    struct{}
	doneMsg     struct{}
)

// put writes text to the node's record page and syncs it, so it is durable when put returns without error.
func put(d Disk, text string) error {
	if err := d.Write(statePage, []byte(text)); err != nil {
		return err
	}
	return d.Sync()
}

// get reads the node's record page; a page never written reads as "".
func get(d Disk) (string, error) {
	data, _, err := d.Read(statePage)
	return string(data), err
}

// Run registers the desk and the two offices and schedules the desk's first step at time 1. The result
// fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config, disks Disks) *Outcome {
	out := &Outcome{}
	if cfg.TwoPhase {
		runTwoPhase(net, clock, mark, disks, out)
	} else {
		runPlain(net, clock, mark, disks, out)
	}
	return out
}

// exampleFaults are the faults of the example: the desk crashes while the roads office's answers are
// still on their way.
func exampleFaults() []sim.Fault {
	return []sim.Fault{
		sim.Delay(roadsNode, deskNode, 0, runUntilMs, 30, 40),
		sim.Crash(deskNode, 25, 85),
	}
}

// Scenario runs one config in a simulated world with the example's faults.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: exampleFaults()})
	out := Run(w, w, w.Log, cfg, Disks{Desk: w.Disk(deskNode), Roads: w.Disk(roadsNode), Parks: w.Disk(parksNode)})
	w.Run(runUntilMs)
	return out, w
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Correct is the one invariant: both offices end with the same outcome, a permit at each or at neither.
func Correct(o Outcome) bool { return applied(o.Final[0]) == applied(o.Final[1]) }

// BlockedMs is the longest time an office was prepared and had no decision: from its durable promise to its
// durable decision, or to the end of the run when it never decided.
func BlockedMs(o Outcome, endMs int64) int64 {
	longest := int64(0)
	for i := range o.PreparedAt {
		if o.PreparedAt[i] == 0 {
			continue
		}
		until := endMs
		if o.DecidedAt[i] != 0 {
			until = o.DecidedAt[i]
		}
		longest = max(longest, until-o.PreparedAt[i])
	}
	return longest
}
