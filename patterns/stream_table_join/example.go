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

// Marker records stage boundaries and each bill, for diagrams.
type Marker interface {
	Mark(node, tag string)
	Result(node, name, data string)
}

// Lots is how many car parks the tariff table has a rate for. LotNames and StartRates give each one's name
// and its hourly rate when the run begins.
const Lots = 3

var (
	LotNames   = [Lots]string{"A", "B", "C"}
	StartRates = [Lots]int64{4, 6, 3}
)

// Exit is one car leaving a lot after Hours hours, at time At.
type Exit struct {
	At    int64
	Lot   int
	Hours int64
}

// RateChange sets the hourly rate of a lot at time At.
type RateChange struct {
	At   int64
	Lot  int
	Rate int64
}

// Config is one run. The joiner always reads the table once at the start. With Stream the table also publishes
// each rate change, and the joiner keeps its copy of the table current from that stream.
type Config struct {
	Stream  bool
	Exits   []Exit
	Changes []RateChange
}

// Bill is what the joiner charged for one exit: the rate it joined with and the amount.
type Bill struct {
	Exit   int
	Rate   int64
	Amount int64
}

// Outcome is what the run came to. It fills in as the simulation runs.
type Outcome struct {
	Bills []Bill
}

// TrueRate is the rate in force for exit i at the time it left: the latest change to its lot made before that
// time, or the starting rate when there is none.
func TrueRate(cfg Config, i int) int64 {
	e := cfg.Exits[i]
	rate, at := StartRates[e.Lot], int64(-1)
	for _, c := range cfg.Changes {
		if c.Lot == e.Lot && c.At < e.At && c.At > at {
			rate, at = c.Rate, c.At
		}
	}
	return rate
}

// OutOfDate lists the exits whose bill used a rate other than the one in force when the car left.
func OutOfDate(cfg Config, o Outcome) []int {
	var wrong []int
	for _, b := range o.Bills {
		if b.Rate != TrueRate(cfg, b.Exit) {
			wrong = append(wrong, b.Exit)
		}
	}
	return wrong
}

const (
	gateNode   = "gate"
	tariffNode = "tariff"
	joinerNode = "joiner"
)

type snapshotReq struct{}

type snapshotResp struct {
	Rates    [Lots]int64
	Versions [Lots]int64
}

type rateChange struct {
	Lot     int
	Rate    int64
	Version int64
}

type exitEvent struct {
	Exit  int
	Lot   int
	Hours int64
}

// once is true the first time it is asked, so a stage is marked once.
type once struct{ done bool }

func (o *once) first() bool {
	if o.done {
		return false
	}
	o.done = true
	return true
}

// tariff is the table. It numbers each lot's changes, answers a snapshot request, and with Stream publishes every
// change to the joiner.
type tariff struct {
	net     Net
	mark    Marker
	stream  bool
	rate    [Lots]int64
	version [Lots]int64
	marked  *once
}

func (t *tariff) Receive(from string, msg any) {
	if _, ok := msg.(snapshotReq); ok {
		t.net.Send(tariffNode, from, snapshotResp{Rates: t.rate, Versions: t.version})
	}
}

func (t *tariff) apply(c RateChange) {
	if t.marked.first() {
		t.mark.Mark(tariffNode, "update")
	}
	t.rate[c.Lot] = c.Rate
	t.version[c.Lot]++
	if t.stream {
		t.net.Send(tariffNode, joinerNode, rateChange{Lot: c.Lot, Rate: c.Rate, Version: t.version[c.Lot]})
	}
}

// joiner bills each exit with the rate in its local copy of the table. A copy entry is replaced only by a
// higher version, so a snapshot and a change that cross, or arrive twice, leave the newest rate.
type joiner struct {
	net     Net
	mark    Marker
	out     *Outcome
	rate    [Lots]int64
	version [Lots]int64
	loaded  bool
	waiting []exitEvent
	snap    *once
	joined  *once
}

func (j *joiner) start() { j.net.Send(joinerNode, tariffNode, snapshotReq{}) }

func (j *joiner) take(lot int, rate, version int64) {
	if version > j.version[lot] {
		j.rate[lot], j.version[lot] = rate, version
	}
}

func (j *joiner) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case snapshotResp:
		for lot := 0; lot < Lots; lot++ {
			j.take(lot, m.Rates[lot], m.Versions[lot])
		}
		j.loaded = true
		if j.snap.first() {
			j.mark.Mark(joinerNode, "snapshot")
		}
		for _, e := range j.waiting {
			j.bill(e)
		}
		j.waiting = nil
	case rateChange:
		j.take(m.Lot, m.Rate, m.Version)
	case exitEvent:
		if !j.loaded {
			j.waiting = append(j.waiting, m)
			return
		}
		j.bill(m)
	}
}

func (j *joiner) bill(e exitEvent) {
	if j.joined.first() {
		j.mark.Mark(joinerNode, "join")
	}
	b := Bill{Exit: e.Exit, Rate: j.rate[e.Lot], Amount: j.rate[e.Lot] * e.Hours}
	j.out.Bills = append(j.out.Bills, b)
	j.mark.Result(joinerNode, "bill", "exit "+strconv.Itoa(e.Exit+1)+" lot "+LotNames[e.Lot]+" "+
		strconv.FormatInt(e.Hours, 10)+" h at "+strconv.FormatInt(b.Rate, 10)+" = "+strconv.FormatInt(b.Amount, 10))
}

// gate sends each exit to the joiner.
type gate struct{ net Net }

func (gate) Receive(string, any) {}

// Run registers the gate, the table and the joiner, and schedules the joiner's snapshot request at time 0, every
// rate change and every exit. The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	t := &tariff{net: net, mark: mark, stream: cfg.Stream, rate: StartRates, marked: &once{}}
	j := &joiner{net: net, mark: mark, out: out, snap: &once{}, joined: &once{}}
	for lot := range j.version {
		j.version[lot] = -1
	}
	net.AddNode(tariffNode, t)
	net.AddNode(joinerNode, j)
	net.AddNode(gateNode, gate{net: net})
	clock.After(joinerNode, 0, j.start)
	for _, c := range cfg.Changes {
		clock.After(tariffNode, c.At, func() { t.apply(c) })
	}
	for i, e := range cfg.Exits {
		ev := exitEvent{Exit: i, Lot: e.Lot, Hours: e.Hours}
		clock.After(gateNode, e.At, func() { net.Send(gateNode, joinerNode, ev) })
	}
	return out
}

const runUntilMs = 500

// Scenario runs one config in a simulated world with the given options.
func Scenario(seed uint64, cfg Config, opts sim.Options) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, opts)
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}
