package main

import (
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

// Config picks how the dispatcher decides a taxi is gone. With Adaptive false it waits FixedMs after each
// message. With Adaptive true it waits for the mean gap between recent messages plus deviations times their
// mean deviation, and until it has minSamples gaps it waits bootstrapMs.
type Config struct {
	Adaptive bool
	FixedMs  int64
}

// Outcome is what the dispatcher concluded. It fills in as the simulation runs.
type Outcome struct {
	Beats        int     // messages the dispatcher received
	Suspicions   []int64 // the time of each suspicion, in order
	Recants      int     // suspicions taken back because a message arrived afterwards
	SuspectedEnd bool    // true when the dispatcher ends the run suspecting the taxi
}

const (
	taxi        = "taxi"
	dispatcher  = "dispatcher"
	intervalMs  = 100 // the taxi sends a message this often
	minSamples  = 8   // gaps needed before the adaptive timeout replaces the bootstrap
	windowGaps  = 20  // the adaptive timeout looks at this many recent gaps
	deviations  = 4   // the adaptive timeout adds this many mean deviations to the mean gap
	bootstrapMs = 400 // the adaptive timeout before it has MinSamples gaps
)

type beat struct{ Seq int64 }

// sender is the taxi: it sends one message every intervalMs until its radio dies.
type sender struct {
	net   Net
	clock Clock
	seq   int64
}

func (s *sender) Receive(string, any) {}

func (s *sender) tick() {
	s.seq++
	s.net.Send(taxi, dispatcher, beat{Seq: s.seq})
	s.clock.After(taxi, intervalMs, s.tick)
}

// monitor is the dispatcher's failure detector.
type monitor struct {
	cfg        Config
	clock      Clock
	mark       Marker
	out        *Outcome
	lastAt     int64
	gaps       []int64
	generation int64
	suspected  bool
}

func (m *monitor) Receive(_ string, msg any) {
	if _, ok := msg.(beat); !ok {
		return
	}
	now := m.clock.Now()
	if m.out.Beats == 0 {
		m.mark.Mark(dispatcher, "beat")
	} else {
		m.gaps = append(m.gaps, now-m.lastAt)
		if len(m.gaps) > windowGaps {
			m.gaps = m.gaps[1:]
		}
	}
	m.out.Beats++
	m.lastAt = now
	if m.suspected {
		m.suspected = false
		m.out.Recants++
		m.mark.Mark(dispatcher, "recant")
	}
	m.out.SuspectedEnd = false
	m.generation++
	gen := m.generation
	m.clock.After(dispatcher, m.timeout(), func() { m.expire(gen) })
}

// expire suspects the taxi when no message has arrived since the timer was set.
func (m *monitor) expire(gen int64) {
	if gen != m.generation || m.suspected {
		return
	}
	m.suspected = true
	m.out.SuspectedEnd = true
	m.out.Suspicions = append(m.out.Suspicions, m.clock.Now())
	m.mark.Mark(dispatcher, "suspect")
}

// timeout is how long to wait for the next message, from the gaps seen so far.
func (m *monitor) timeout() int64 {
	if !m.cfg.Adaptive {
		return m.cfg.FixedMs
	}
	if len(m.gaps) < minSamples {
		return bootstrapMs
	}
	return meanOf(m.gaps) + deviations*meanDeviation(m.gaps)
}

func meanOf(values []int64) int64 {
	sum := int64(0)
	for _, v := range values {
		sum += v
	}
	return sum / int64(len(values))
}

// meanDeviation is the average distance of the values from their mean.
func meanDeviation(values []int64) int64 {
	mean, sum := meanOf(values), int64(0)
	for _, v := range values {
		sum += max(v-mean, mean-v)
	}
	return sum / int64(len(values))
}

// Run registers the taxi and the dispatcher and starts the taxi's messages at time 0.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	s := &sender{net: net, clock: clock}
	net.AddNode(taxi, s)
	net.AddNode(dispatcher, &monitor{cfg: cfg, clock: clock, mark: mark, out: out})
	clock.After(taxi, 0, s.tick)
	return out
}

// FalseSuspicions counts the suspicions raised before the taxi's radio died at diedAt.
func FalseSuspicions(o Outcome, diedAt int64) int64 {
	n := int64(0)
	for _, at := range o.Suspicions {
		if at < diedAt {
			n++
		}
	}
	return n
}

// DetectedAfter is the time from the radio dying to the dispatcher's last suspicion, and false when the
// dispatcher never ends up suspecting.
func DetectedAfter(o Outcome, diedAt int64) (int64, bool) {
	if !o.SuspectedEnd || len(o.Suspicions) == 0 {
		return 0, false
	}
	return slices.Max(o.Suspicions) - diedAt, true
}

// Scenario describes one simulated day for the taxi: how long the radio link delays a message beyond its
// floor, and when the radio dies.
type Scenario struct {
	Seed       uint64
	SpreadMs   int64 // messages take delayFloorMs to delayFloorMs+SpreadMs
	DiedAtMs   int64
	RunUntilMs int64
}

const delayFloorMs = 20

// Simulate runs one config in a simulated world: every message from the taxi is delayed by the scenario's
// range and the taxi's radio dies at DiedAtMs.
func Simulate(sc Scenario, cfg Config, maxEvents int64) (*Outcome, *sim.World) {
	faults := []sim.Fault{
		sim.Delay(taxi, dispatcher, 0, sc.RunUntilMs, delayFloorMs, delayFloorMs+sc.SpreadMs),
		sim.Crash(taxi, sc.DiedAtMs, sc.RunUntilMs),
	}
	w := sim.NewWorld(sc.Seed, sim.Options{Faults: faults, MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(sc.RunUntilMs)
	return out, w
}
