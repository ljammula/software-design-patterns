package main

import (
	"slices"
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

// Marker records stage boundaries and per-reading results for diagrams.
type Marker interface {
	Mark(node, tag string)
	Result(node, name, data string)
}

// Config is one run. A hive sensor sends Readings readings to a broker, one every sendEveryMs. With Log set the
// broker keeps every reading in order and the consumer commits its offset after storing each one; otherwise the
// broker hands each reading out once and forgets it.
type Config struct {
	Log      bool
	Readings int
}

// Outcome is what the run came to. It fills in as the simulation runs.
type Outcome struct {
	Stored     []int64 // reading numbers the consumer wrote to its database, in order, repeats included
	Restarts   int
	DoneAt     int64 // when every reading had been stored, or 0
	LastOffset int   // the offset the broker holds as committed at the end (log only)
}

const (
	sensorNode   = "sensor"
	brokerNode   = "broker"
	consumerNode = "consumer"
	sendEveryMs  = 40 // gap between two readings
	pollMs       = 10 // wait before asking an empty broker again
	storeMs      = 15 // time the consumer takes to store a reading
	commitGapMs  = 6  // time between storing a reading and telling the broker
)

type produce struct{ ID int64 }

type fetch struct {
	Gen    int
	Offset int
}

type fetchResp struct {
	Gen    int
	Empty  bool
	ID     int64
	Offset int
}

type commit struct {
	Gen    int
	Offset int
}

type commitAck struct{ Gen int }

type offsetReq struct{ Gen int }

type offsetResp struct {
	Gen    int
	Offset int
}

// broker keeps the readings. As a queue it removes a reading the moment it hands it out; as a log it keeps
// every reading at a fixed position and remembers the offset the consumer has committed.
type broker struct {
	net       Net
	log       bool
	readings  []int64
	committed int
	out       *Outcome
}

func (b *broker) Receive(from string, msg any) {
	switch m := msg.(type) {
	case produce:
		b.readings = append(b.readings, m.ID)
	case fetch:
		b.net.Send(brokerNode, from, b.next(m))
	case commit:
		b.committed = max(b.committed, m.Offset)
		b.out.LastOffset = b.committed
		b.net.Send(brokerNode, from, commitAck{Gen: m.Gen})
	case offsetReq:
		b.net.Send(brokerNode, from, offsetResp{Gen: m.Gen, Offset: b.committed})
	}
}

// next answers a fetch: the reading at the asked offset (log) or the oldest reading, which is removed (queue).
func (b *broker) next(m fetch) fetchResp {
	if b.log {
		if m.Offset < len(b.readings) {
			return fetchResp{Gen: m.Gen, ID: b.readings[m.Offset], Offset: m.Offset}
		}
		return fetchResp{Gen: m.Gen, Empty: true}
	}
	if len(b.readings) == 0 {
		return fetchResp{Gen: m.Gen, Empty: true}
	}
	id := b.readings[0]
	b.readings = b.readings[1:]
	return fetchResp{Gen: m.Gen, ID: id}
}

// stageMarks makes each stage tag appear once, at its first occurrence.
type stageMarks struct{ seen []string }

func (s *stageMarks) first(tag string) bool {
	if slices.Contains(s.seen, tag) {
		return false
	}
	s.seen = append(s.seen, tag)
	return true
}

// consumer fetches one reading at a time, stores it, and with a log commits the next offset. Its memory is lost
// in a crash; what it stored in its database and what the broker holds are not.
type consumer struct {
	net    Net
	clock  Clock
	mark   Marker
	cfg    Config
	out    *Outcome
	stages *stageMarks
	gen    int // bumped at each restart: replies for an earlier life are ignored
	pos    int // log: the next offset to fetch
}

// Restart runs when the crashed consumer is brought back. A log consumer asks the broker where to resume.
func (c *consumer) Restart() {
	c.gen++
	c.out.Restarts++
	if c.stages.first("resume") {
		c.mark.Mark(consumerNode, "resume")
	}
	if c.cfg.Log {
		c.net.Send(consumerNode, brokerNode, offsetReq{Gen: c.gen})
		return
	}
	c.poll()
}

func (c *consumer) poll() {
	c.net.Send(consumerNode, brokerNode, fetch{Gen: c.gen, Offset: c.pos})
}

func (c *consumer) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case fetchResp:
		if m.Gen != c.gen {
			return
		}
		if m.Empty {
			c.clock.After(consumerNode, pollMs, c.poll)
			return
		}
		c.clock.After(consumerNode, storeMs, func() { c.store(m) })
	case offsetResp:
		if m.Gen == c.gen {
			c.pos = m.Offset
			c.poll()
		}
	case commitAck:
		if m.Gen == c.gen {
			c.poll()
		}
	}
}

// store writes a reading to the consumer's database. A log consumer then commits; a queue consumer moves on.
func (c *consumer) store(m fetchResp) {
	c.out.Stored = append(c.out.Stored, m.ID)
	c.mark.Result(consumerNode, "stored", strconv.FormatInt(m.ID, 10))
	if c.stages.first("process") {
		c.mark.Mark(consumerNode, "process")
	}
	if len(distinct(c.out.Stored)) == c.cfg.Readings && c.out.DoneAt == 0 {
		c.out.DoneAt = c.clock.Now()
		c.mark.Mark(consumerNode, "caught_up")
	}
	if !c.cfg.Log {
		c.poll()
		return
	}
	gen := c.gen
	c.clock.After(consumerNode, commitGapMs, func() {
		c.pos = m.Offset + 1
		c.net.Send(consumerNode, brokerNode, commit{Gen: gen, Offset: m.Offset + 1})
	})
}

// distinct is the sorted set of values in a list.
func distinct(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

// sensor sends reading number i (from 1) at i-1 times the gap.
type sensor struct {
	net  Net
	mark Marker
}

func (s *sensor) Receive(string, any) {}

func (s *sensor) send(id int64) {
	if id == 1 {
		s.mark.Mark(sensorNode, "produce")
	}
	s.net.Send(sensorNode, brokerNode, produce{ID: id})
}

// Run registers the sensor, the broker and the consumer, and schedules the readings and the consumer's first
// fetch at time 0. The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	net.AddNode(brokerNode, &broker{net: net, log: cfg.Log, out: out})
	s := &sensor{net: net, mark: mark}
	net.AddNode(sensorNode, s)
	c := &consumer{net: net, clock: clock, mark: mark, cfg: cfg, out: out, stages: &stageMarks{}}
	net.AddNode(consumerNode, c)
	for i := 1; i <= cfg.Readings; i++ {
		id := int64(i)
		clock.After(sensorNode, int64(i-1)*sendEveryMs, func() { s.send(id) })
	}
	clock.After(consumerNode, 0, c.poll)
	return out
}

const runUntilMs = 1500

// Scenario runs one config in a simulated world with the given faults and the world's default message delays.
func Scenario(seed uint64, cfg Config, faults []sim.Fault, maxEvents int64) (*Outcome, *sim.World) {
	return scenarioIn(seed, cfg, sim.Options{Faults: faults, MaxEvents: maxEvents})
}

// scenarioIn runs one config in a simulated world with the given options.
func scenarioIn(seed uint64, cfg Config, opts sim.Options) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, opts)
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}

// Missing lists the reading numbers from 1 to want that never reached the database.
func Missing(o Outcome, want int) []int64 {
	var missing []int64
	for id := int64(1); id <= int64(want); id++ {
		if !slices.Contains(o.Stored, id) {
			missing = append(missing, id)
		}
	}
	return missing
}

// Repeated lists the readings stored more than once, in number order.
func Repeated(o Outcome) []int64 {
	var repeated []int64
	for _, id := range distinct(o.Stored) {
		first := slices.Index(o.Stored, id)
		if slices.Contains(o.Stored[first+1:], id) {
			repeated = append(repeated, id)
		}
	}
	return repeated
}
