package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type sent struct {
	from, to string
	msg      any
}

// fakeNet queues every send and delivers first in, first out when told to; sends to silent nodes are lost.
type fakeNet struct {
	handlers map[string]sim.Handler
	silent   []string
	queue    []sent
	log      []sent
}

func newNet(silent ...string) *fakeNet {
	return &fakeNet{handlers: map[string]sim.Handler{}, silent: silent}
}

func (n *fakeNet) AddNode(name string, h sim.Handler) { n.handlers[name] = h }

func (n *fakeNet) Send(from, to string, msg any) {
	n.log = append(n.log, sent{from, to, msg})
	if !slices.Contains(n.silent, to) {
		n.queue = append(n.queue, sent{from, to, msg})
	}
}

func (n *fakeNet) deliver(count int) {
	for ; count > 0 && len(n.queue) > 0; count-- {
		s := n.queue[0]
		n.queue = n.queue[1:]
		n.handlers[s.to].Receive(s.from, s.msg)
	}
}

func (n *fakeNet) flush() { n.deliver(1 << 20) }

type timer struct {
	at int64
	fn func()
}

type fakeClock struct {
	now    int64
	timers []timer
	net    *fakeNet
}

func (c *fakeClock) Now() int64 { return c.now }

func (c *fakeClock) After(_ string, ms int64, fn func()) {
	c.timers = append(c.timers, timer{c.now + ms, fn})
}

// runUntil fires every timer due at or before t, earliest first, delivering queued messages after each.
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
		c.net.flush()
	}
}

type fakeMarks struct{ tags []string }

func (m *fakeMarks) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func setup(cfg Config, silent ...string) (*Outcome, *fakeNet, *fakeClock, *fakeMarks) {
	n, m := newNet(silent...), &fakeMarks{}
	c := &fakeClock{net: n}
	return Run(n, c, m, cfg), n, c, m
}

func oneReader(writeBack bool, at int64) Config {
	// the write comes long after the read, so tests set up the posts by hand
	return Config{WriteBack: writeBack, WriteAt: 900, Readers: []Reader{{Name: "hiker-a", At: at}}}
}

func readOf(o *Outcome, client string) Op {
	for _, op := range o.Ops {
		if op.Client == client {
			return op
		}
	}
	return Op{}
}

func TestWriteReturnsAfterTwoAcknowledgements(t *testing.T) {
	cfg := Config{WriteAt: 0, Readers: []Reader{{Name: "hiker-a", At: 500}}}
	out, _, c, _ := setup(cfg, "radio-2", "radio-3")
	c.runUntil(100)
	if readOf(out, writerName).Done {
		t.Fatal("write returned on one of two acknowledgements")
	}
	out2, _, c2, _ := setup(cfg, "radio-3")
	c2.runUntil(100)
	if !readOf(out2, writerName).Done {
		t.Fatal("write did not return with two posts answering")
	}
}

func TestReadWithoutWriteBackReturnsTheNewestOfTheFirstTwoReplies(t *testing.T) {
	// radio-3 holds the new level but answers last, so the first two replies are both old
	out, n, c, _ := setup(oneReader(false, 5))
	n.handlers["radio-3"].Receive(writerName, store{ID: 9, Stamp: 1, Value: red})
	n.queue = nil
	c.runUntil(10)
	if op := readOf(out, "hiker-a"); !op.Done || op.Value != green {
		t.Fatalf("read %+v, want green from the first two replies", op)
	}
}

func TestReadWithoutWriteBackSeesTheWriteWhenAReplyHoldsIt(t *testing.T) {
	out, n, c, _ := setup(oneReader(false, 5))
	n.handlers["radio-2"].Receive(writerName, store{ID: 9, Stamp: 1, Value: red})
	n.queue = nil
	c.runUntil(10)
	if op := readOf(out, "hiker-a"); op.Value != red {
		t.Fatalf("read %+v, want red", op)
	}
}

func TestWriteBackStoresTheNewestValueOnEveryPostAndWaitsForTwoAcks(t *testing.T) {
	out, n, c, _ := setup(oneReader(true, 5), "radio-2", "radio-3")
	n.handlers["radio-1"].Receive(writerName, store{ID: 9, Stamp: 1, Value: red})
	n.queue = nil
	// the other two posts are silent, so only radio-1 can answer: the read cannot even finish phase one
	c.runUntil(100)
	if readOf(out, "hiker-a").Done {
		t.Fatal("the read returned on one reply")
	}
	out2, n2, c2, _ := setup(oneReader(true, 5))
	n2.handlers["radio-2"].Receive(writerName, store{ID: 9, Stamp: 1, Value: red})
	n2.queue = nil
	c2.runUntil(100)
	op := readOf(out2, "hiker-a")
	if !op.Done || op.Value != red {
		t.Fatalf("read %+v", op)
	}
	stores := 0
	for _, s := range n2.log {
		if m, ok := s.msg.(store); ok && s.from == "hiker-a" && m.Stamp == 1 && m.Value == red {
			stores++
		}
	}
	if stores != posts {
		t.Fatalf("write-back sent %d stores, want %d", stores, posts)
	}
}

func TestWriteBackPutsTheValueOnAPostThatLackedIt(t *testing.T) {
	_, n, c, _ := setup(oneReader(true, 5))
	n.handlers["radio-1"].Receive(writerName, store{ID: 9, Stamp: 1, Value: red})
	n.queue = nil
	c.runUntil(100)
	have := 0
	for i := 1; i <= posts; i++ {
		if p := n.handlers[postName(i)].(*post); p.stamp == 1 && p.value == red {
			have++
		}
	}
	if have < quorumSize {
		t.Fatalf("%d posts hold the value after the read, want at least %d", have, quorumSize)
	}
}

func TestAPostKeepsTheHigherStamp(t *testing.T) {
	n := newNet()
	p := &post{name: "radio-1", net: n, value: green}
	n.AddNode("client", &fakeMarksHandler{})
	p.Receive("client", store{ID: 1, Stamp: 2, Value: red})
	p.Receive("client", store{ID: 2, Stamp: 1, Value: green})
	if p.stamp != 2 || p.value != red {
		t.Fatalf("post %+v", p)
	}
}

type fakeMarksHandler struct{}

func (*fakeMarksHandler) Receive(string, any) {}

func TestASecondReaderStartsAfterTheFirstHasReturned(t *testing.T) {
	cfg := Config{Readers: []Reader{{Name: "hiker-a", At: 5}, {Name: "hiker-b", Follows: "hiker-a", Gap: 20}}}
	out, _, c, _ := setup(cfg)
	c.runUntil(200)
	a, b := readOf(out, "hiker-a"), readOf(out, "hiker-b")
	if !a.Done || !b.Done || b.Start != a.End+20 {
		t.Fatalf("a %+v, b %+v", a, b)
	}
}

func TestMarksNameTheFirstTwoReaders(t *testing.T) {
	cfg := Config{Readers: []Reader{{Name: "hiker-a", At: 5}, {Name: "hiker-b", At: 40}, {Name: "hiker-c", At: 60}}}
	_, _, c, m := setup(cfg)
	c.runUntil(300)
	want := []string{"warden:write", "hiker-a:read_first", "hiker-a:read_first_done", "hiker-b:read_second", "hiker-b:read_second_done"}
	for _, tag := range want {
		if !slices.Contains(m.tags, tag) {
			t.Errorf("no mark %s in %v", tag, m.tags)
		}
	}
	if len(m.tags) != len(want) {
		t.Errorf("marks %v: the third reader should leave none", m.tags)
	}
}

func TestALateReplyAfterTheReadReturnedIsIgnored(t *testing.T) {
	out, n, c, _ := setup(oneReader(false, 5))
	c.runUntil(100)
	n.handlers["hiker-a"].Receive("radio-3", queryReply{ID: 1, Stamp: 1, Value: red})
	if op := readOf(out, "hiker-a"); op.Value != green {
		t.Fatalf("a late reply changed a returned read: %+v", op)
	}
}

func TestSimulatedWorldWithoutWriteBackIsNotLinearizableAndWithItIs(t *testing.T) {
	without, _ := Scenario(exampleSeed, exampleConfig(false), exampleFaults())
	with, _ := Scenario(exampleSeed, exampleConfig(true), exampleFaults())
	a, b := readOf(without, "hiker-a"), readOf(without, "hiker-b")
	if a.Value != red || b.Value != green || b.Start <= a.End || Linearizable(without.Ops) {
		t.Fatalf("without: a %+v b %+v", a, b)
	}
	a, b = readOf(with, "hiker-a"), readOf(with, "hiker-b")
	if a.Value != red || b.Value != red || !Linearizable(with.Ops) {
		t.Fatalf("with: a %+v b %+v", a, b)
	}
}
