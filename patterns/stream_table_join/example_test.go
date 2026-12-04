package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously.
type fakeNet struct {
	handlers map[string]sim.Handler
	sends    []string
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	if n.handlers == nil {
		n.handlers = map[string]sim.Handler{}
	}
	n.handlers[name] = h
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, from+">"+to)
	n.handlers[to].Receive(from, msg)
}

type timer struct {
	at int64
	fn func()
}

// fakeClock runs timers in time order when told to.
type fakeClock struct {
	now    int64
	timers []timer
}

func (c *fakeClock) Now() int64 { return c.now }

func (c *fakeClock) After(_ string, ms int64, fn func()) {
	c.timers = append(c.timers, timer{c.now + ms, fn})
}

func (c *fakeClock) runUntil(t int64) {
	for {
		slices.SortStableFunc(c.timers, func(a, b timer) int { return int(a.at - b.at) })
		if len(c.timers) == 0 || c.timers[0].at > t {
			c.now = max(c.now, t)
			return
		}
		next := c.timers[0]
		c.timers = c.timers[1:]
		c.now = next.at
		next.fn()
	}
}

type fakeMarks struct{ tags, results []string }

func (m *fakeMarks) Mark(_, tag string)          { m.tags = append(m.tags, tag) }
func (m *fakeMarks) Result(_, name, data string) { m.results = append(m.results, name+" "+data) }

func twoExits() []Exit { return []Exit{{At: 30, Lot: 1, Hours: 1}, {At: 110, Lot: 1, Hours: 2}} }

func rates(o *Outcome) []int64 {
	var r []int64
	for _, b := range o.Bills {
		r = append(r, b.Rate)
	}
	return r
}

func runConfig(cfg Config) (*Outcome, *fakeMarks) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarks{}
	out := Run(n, c, m, cfg)
	c.runUntil(runUntilMs)
	return out, m
}

func TestWithoutAStreamTheServiceKeepsTheRatesItRead(t *testing.T) {
	cfg := Config{Exits: twoExits(), Changes: []RateChange{{At: 90, Lot: 1, Rate: 9}}}
	out, _ := runConfig(cfg)
	if !slices.Equal(rates(out), []int64{6, 6}) || len(OutOfDate(cfg, *out)) != 1 || OutOfDate(cfg, *out)[0] != 1 {
		t.Fatalf("rates %v, out of date %v", rates(out), OutOfDate(cfg, *out))
	}
}

func TestWithAStreamALaterExitUsesTheNewRate(t *testing.T) {
	cfg := Config{Stream: true, Exits: twoExits(), Changes: []RateChange{{At: 90, Lot: 1, Rate: 9}}}
	out, _ := runConfig(cfg)
	if !slices.Equal(rates(out), []int64{6, 9}) || out.Bills[1].Amount != 18 || len(OutOfDate(cfg, *out)) != 0 {
		t.Fatalf("rates %v, bills %+v", rates(out), out.Bills)
	}
}

func newJoiner() (*joiner, *Outcome) {
	out := &Outcome{}
	return &joiner{net: &fakeNet{}, mark: &fakeMarks{}, out: out, version: [Lots]int64{-1, -1, -1}, snap: &once{}, joined: &once{}}, out
}

func TestAChangeMadeBeforeTheReadIsInTheSnapshotEvenWithoutAStream(t *testing.T) {
	n := &fakeNet{}
	j, out := newJoiner()
	j.net = n
	n.AddNode(joinerNode, j)
	n.AddNode(tariffNode, &tariff{net: n, mark: &fakeMarks{}, rate: StartRates, marked: &once{}})
	n.handlers[tariffNode].(*tariff).apply(RateChange{At: 0, Lot: 1, Rate: 9})
	j.start()
	j.Receive(gateNode, exitEvent{Exit: 0, Lot: 1, Hours: 1})
	if len(out.Bills) != 1 || out.Bills[0].Rate != 9 {
		t.Fatalf("bills %+v: the read happens after the change", out.Bills)
	}
}

func TestAnOlderRateNeverReplacesANewerOne(t *testing.T) {
	j, out := newJoiner()
	j.Receive(tariffNode, rateChange{Lot: 1, Rate: 9, Version: 2})
	j.Receive(tariffNode, rateChange{Lot: 1, Rate: 7, Version: 1})
	j.Receive(tariffNode, snapshotResp{Rates: [Lots]int64{4, 7, 3}, Versions: [Lots]int64{0, 1, 0}})
	j.Receive(gateNode, exitEvent{Exit: 0, Lot: 1, Hours: 1})
	if len(out.Bills) != 1 || out.Bills[0].Rate != 9 {
		t.Fatalf("bills %+v: a version 1 rate replaced version 2", out.Bills)
	}
}

func TestExitsBeforeTheSnapshotWaitForIt(t *testing.T) {
	j, out := newJoiner()
	j.Receive(gateNode, exitEvent{Exit: 0, Lot: 0, Hours: 2})
	if len(out.Bills) != 0 {
		t.Fatalf("billed before the table was read: %+v", out.Bills)
	}
	j.Receive(tariffNode, snapshotResp{Rates: StartRates, Versions: [Lots]int64{}})
	if len(out.Bills) != 1 || out.Bills[0].Amount != 8 {
		t.Fatalf("bills %+v after the snapshot", out.Bills)
	}
}

func TestTrueRateIsTheLatestChangeBeforeTheExit(t *testing.T) {
	cfg := Config{Exits: []Exit{{At: 50, Lot: 1}, {At: 100, Lot: 1}, {At: 100, Lot: 2}},
		Changes: []RateChange{{At: 20, Lot: 1, Rate: 8}, {At: 60, Lot: 1, Rate: 9}, {At: 100, Lot: 1, Rate: 5}, {At: 10, Lot: 0, Rate: 1}}}
	want := []int64{8, 9, StartRates[2]}
	for i, w := range want {
		if got := TrueRate(cfg, i); got != w {
			t.Errorf("exit %d: rate %d, want %d", i, got, w)
		}
	}
}

func TestOutOfDateListsOnlyBillsAtAnotherRate(t *testing.T) {
	cfg := Config{Exits: twoExits(), Changes: []RateChange{{At: 90, Lot: 1, Rate: 9}}}
	o := Outcome{Bills: []Bill{{Exit: 0, Rate: 6}, {Exit: 1, Rate: 6}}}
	if got := OutOfDate(cfg, o); !slices.Equal(got, []int{1}) {
		t.Fatalf("got %v", got)
	}
	o.Bills[1].Rate = 9
	if got := OutOfDate(cfg, o); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestOnlyTheStreamArmSendsRateChanges(t *testing.T) {
	cfg := Config{Exits: twoExits(), Changes: []RateChange{{At: 90, Lot: 1, Rate: 9}}}
	for _, stream := range []bool{false, true} {
		cfg.Stream = stream
		n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarks{}
		Run(n, c, m, cfg)
		c.runUntil(runUntilMs)
		if got := slices.Contains(n.sends, tariffNode+">"+joinerNode); !got {
			t.Fatalf("no message from the table to the service: %v", n.sends)
		}
		changes := 0
		for _, s := range n.sends {
			if s == tariffNode+">"+joinerNode {
				changes++
			}
		}
		if want := map[bool]int{false: 1, true: 2}[stream]; changes != want {
			t.Errorf("stream %v: %d table messages, want %d", stream, changes, want)
		}
	}
}

func TestEachStageIsMarkedOnce(t *testing.T) {
	_, m := runConfig(Config{Stream: true, Exits: twoExits(), Changes: []RateChange{{At: 90, Lot: 1, Rate: 9}}})
	for _, tag := range []string{"snapshot", "join", "update"} {
		n := 0
		for _, g := range m.tags {
			if g == tag {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s marked %d times", tag, n)
		}
	}
	if len(m.results) != 2 {
		t.Errorf("results %v", m.results)
	}
}

func TestSimulatedWorldTheOnceReadTableMissesTheChangeAndTheStreamDoesNot(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), sim.Options{})
	if got := OutOfDate(exampleConfig(false), *without); !slices.Equal(got, []int{2, 4}) {
		t.Fatalf("without a stream: out of date %v", got)
	}
	with, _ := Scenario(exampleSeed, exampleConfig(true), sim.Options{})
	if got := OutOfDate(exampleConfig(true), *with); len(got) != 0 || len(with.Bills) != 6 {
		t.Fatalf("with a stream: out of date %v, %d bills", got, len(with.Bills))
	}
}
