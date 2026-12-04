package main

import (
	"errors"
	"strconv"
	"strings"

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

// Recorder records stage boundaries for diagrams and client-visible results.
type Recorder interface {
	Mark(node, tag string)
	Result(node, name, data string)
}

// Config describes one run: how the monitors read a message, how many monitors and rounds there are, and
// when each monitor is upgraded. UpgradeAt[i] is the time monitor i+1 switches to release 2.
type Config struct {
	Tolerant  bool
	Monitors  int
	Rounds    int
	UpgradeAt []int64
}

// Outcome is what the fleet did with its messages. It fills in as the simulation runs.
type Outcome struct {
	Sent      int64
	Processed int64
	Rejected  int64
}

const roundEveryMs = 25

// readingMsg is one message on the wire: release 1 sends "id=<n> ppm=<v>", release 2 adds "site=<district>".
type readingMsg struct{ Wire string }

var errUnknownField = errors.New("unknown field")
var errMissingField = errors.New("missing field")

// decode reads a message as a monitor of the given release. A strict reader refuses a field it does not
// know and a field it needs but did not get. A tolerant reader skips unknown fields and fills in a default
// for a missing one.
func decode(release int, tolerant bool, wire string) error {
	hasSite := false
	for _, field := range strings.Fields(wire) {
		key, _, _ := strings.Cut(field, "=")
		switch key {
		case "id", "ppm":
		case "site":
			hasSite = true
			if release < 2 && !tolerant {
				return errUnknownField
			}
		default:
			if !tolerant {
				return errUnknownField
			}
		}
	}
	if release >= 2 && !hasSite && !tolerant {
		return errMissingField
	}
	return nil
}

// encode writes a reading in the shape of the sender's release.
func encode(release int, round int, name string) string {
	wire := "id=" + strconv.Itoa(round) + " ppm=" + strconv.Itoa(40+round)
	if release >= 2 {
		wire += " site=district-" + name
	}
	return wire
}

// fleet is the upgrade progress every monitor shares: how many are on release 2, and whether a message
// between two releases has been seen.
type fleet struct {
	total    int
	upgraded int
	crossed  bool
}

type monitor struct {
	name     string
	peers    []string
	net      Net
	rec      Recorder
	tolerant bool
	release  int
	fleet    *fleet
	out      *Outcome
}

func (m *monitor) Receive(from string, msg any) {
	r, ok := msg.(readingMsg)
	if !ok {
		return
	}
	m.noteCrossing(r.Wire)
	if err := decode(m.release, m.tolerant, r.Wire); err != nil {
		m.out.Rejected++
		m.rec.Result(m.name, "rejected", from+": "+err.Error())
		return
	}
	m.out.Processed++
}

// noteCrossing marks the first message whose shape belongs to the other release.
func (m *monitor) noteCrossing(wire string) {
	sentByNew := strings.Contains(wire, "site=")
	if sentByNew != (m.release >= 2) && !m.fleet.crossed {
		m.fleet.crossed = true
		m.rec.Mark(m.name, "cross_release")
	}
}

func (m *monitor) sendRound(round int) {
	for _, to := range m.peers {
		m.out.Sent++
		m.net.Send(m.name, to, readingMsg{Wire: encode(m.release, round, m.name)})
	}
}

func (m *monitor) upgrade() {
	m.release = 2
	m.fleet.upgraded++
	m.rec.Result(m.name, "upgraded", "release 2")
	switch m.fleet.upgraded {
	case 1:
		m.rec.Mark(m.name, "first_upgraded")
	case m.fleet.total:
		m.rec.Mark(m.name, "fleet_upgraded")
	}
}

// Run registers the monitors and schedules each round of readings and each upgrade.
func Run(net Net, clock Clock, rec Recorder, cfg Config) *Outcome {
	out := &Outcome{}
	fl := &fleet{total: cfg.Monitors}
	names := make([]string, cfg.Monitors)
	for i := range names {
		names[i] = "m" + strconv.Itoa(i+1)
	}
	for i, name := range names {
		var peers []string
		for _, other := range names {
			if other != name {
				peers = append(peers, other)
			}
		}
		m := &monitor{name: name, peers: peers, net: net, rec: rec, tolerant: cfg.Tolerant, release: 1, fleet: fl, out: out}
		net.AddNode(name, m)
		for r := 1; r <= cfg.Rounds; r++ {
			round := r
			clock.After(name, int64(r)*roundEveryMs, func() { m.sendRound(round) })
		}
		clock.After(name, cfg.UpgradeAt[i], m.upgrade)
	}
	return out
}
