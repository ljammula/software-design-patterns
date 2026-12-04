package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously. A message for which stale returns a list is not delivered: the store's answer
// is faked instead, so a test can hand the service an out-of-date list.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	stale    func(msg any) (listResp, bool)
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	if to == storeNode && n.stale != nil {
		if resp, ok := n.stale(msg); ok {
			n.handlers[slices.Index(n.names, from)].Receive(storeNode, resp)
			return
		}
	}
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

type timer struct {
	at int64
	fn func()
}

// fakeClock runs timers in time order when told to.
type fakeClock struct{ timers []timer }

func (c *fakeClock) After(_ string, ms int64, fn func()) { c.timers = append(c.timers, timer{ms, fn}) }

func (c *fakeClock) runAll() {
	slices.SortStableFunc(c.timers, func(a, b timer) int { return int(a.at - b.at) })
	for _, t := range c.timers {
		t.fn()
	}
	c.timers = nil
}

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func run(cfg Config, net *fakeNet) (*Outcome, *fakeMarker) {
	c, m := &fakeClock{}, &fakeMarker{}
	out := Run(net, c, m, cfg)
	c.runAll()
	return out, m
}

// tiny is 6 residents on 4 channels, all following channel 0: the example's town with one notice and one view.
func tiny(push bool) Config {
	return Config{
		Push: push, Subscribers: 6, Channels: 4, Big: 6,
		Notices: []Notice{{At: 1, Channel: 0}, {At: 2, Channel: 2}, {At: 3, Channel: 0}},
		Reads:   []ReadAt{{At: 10, Subscriber: 1}},
	}
}

func TestEverySubscriberFollowsThreeDistinctChannelsAndTheFirstBigFollowChannelZero(t *testing.T) {
	cfg := Config{Subscribers: 200, Channels: 10, Big: 50}
	for s := 0; s < cfg.Subscribers; s++ {
		f := follows(cfg, s)
		seen := map[int]bool{}
		for _, c := range f {
			seen[c] = true
			if c < 0 || c >= cfg.Channels {
				t.Fatalf("subscriber %d follows channel %d", s, c)
			}
		}
		if len(f) != followsEach || len(seen) != followsEach || slices.Contains(f, 0) != (s < cfg.Big) {
			t.Fatalf("subscriber %d follows %v", s, f)
		}
	}
	if got := len(followers(cfg)[0]); got != cfg.Big {
		t.Fatalf("channel 0 has %d followers", got)
	}
}

func TestFollowersAreTheInverseOfFollows(t *testing.T) {
	cfg := Config{Subscribers: 30, Channels: 5, Big: 7}
	total := 0
	for c, subs := range followers(cfg) {
		total += len(subs)
		for _, s := range subs {
			if !slices.Contains(follows(cfg, s), c) {
				t.Fatalf("channel %d lists %d, who does not follow it", c, s)
			}
		}
	}
	if total != cfg.Subscribers*followsEach {
		t.Fatalf("%d follows in all", total)
	}
}

func TestNewestAndMergeKeepTheHighestFiveIds(t *testing.T) {
	if got := newest([]int{1, 2, 3, 4, 5, 6, 7}); !slices.Equal(got, []int{3, 4, 5, 6, 7}) {
		t.Fatalf("newest %v", got)
	}
	if got := newest([]int{1, 2}); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("newest of two %v", got)
	}
	if got := mergeNewest([]int{1, 4, 8}, []int{2, 9}, []int{3, 5, 6, 7}); !slices.Equal(got, []int{9, 8, 7, 6, 5}) {
		t.Fatalf("merge %v", got)
	}
	if got := mergeNewest([]int{1}, nil); !slices.Equal(got, []int{1}) {
		t.Fatalf("merge of one %v", got)
	}
}

func TestPullAsksEachFollowedChannelAndWritesOnlyTheChannel(t *testing.T) {
	out, m := run(tiny(false), &fakeNet{})
	if out.Lookups != followsEach || out.Writes != 3 || out.LargestBurst != 1 || out.Reads != 1 || out.CorrectReads != 1 {
		t.Fatalf("%+v", *out)
	}
	for _, tag := range []string{"publisher:notice", "service:stored", "reader:read", "reader:answered"} {
		if !slices.Contains(m.tags, tag) {
			t.Errorf("no mark %s in %v", tag, m.tags)
		}
	}
}

func TestPushCopiesEachNoticeToEveryFollowerAndReadsOneList(t *testing.T) {
	out, _ := run(tiny(true), &fakeNet{})
	// Channel 0 has 6 followers and channel 2 has 4: 3 notices write 3 + 6 + 4 + 6 copies.
	if out.Lookups != 1 || out.Writes != 3+6+4+6 || out.LargestBurst != 7 || out.CorrectReads != 1 {
		t.Fatalf("%+v", *out)
	}
}

func TestViewHoldsTheNewestFiveOfTheFollowedChannelsOnly(t *testing.T) {
	cfg := Config{Subscribers: 6, Channels: 4, Big: 6, Reads: []ReadAt{{At: 100, Subscriber: 0}}}
	// Subscriber 0 follows channels 0, 1, 2. Eight notices on 0, 1, 2, 3 in turn; 3 is not followed.
	for i := 0; i < 8; i++ {
		cfg.Notices = append(cfg.Notices, Notice{At: int64(i), Channel: i % 4})
	}
	for _, push := range []bool{false, true} {
		cfg.Push = push
		out, _ := run(cfg, &fakeNet{})
		if out.CorrectReads != 1 {
			t.Fatalf("push=%v: %+v", push, *out)
		}
	}
}

func TestReaderCountsAStaleViewAsWrong(t *testing.T) {
	// The store hands back an empty inbox: the view is answered but is not the newest notices.
	net := &fakeNet{stale: func(msg any) (listResp, bool) {
		q, ok := msg.(queryInbox)
		return listResp{Req: q.Req}, ok
	}}
	out, _ := run(tiny(true), net)
	if out.Reads != 1 || out.CorrectReads != 0 {
		t.Fatalf("%+v", *out)
	}
}

func TestSimulatedTownReadsOneListWithCopiesAndMoreStoreWorkWithoutThem(t *testing.T) {
	pull, _ := Scenario(exampleSeed, exampleConfig(false), exampleRunMs, 0)
	push, _ := Scenario(exampleSeed, exampleConfig(true), exampleRunMs, 0)
	if pull.CorrectReads != 6 || push.CorrectReads != 6 {
		t.Fatalf("correct views: %d and %d", pull.CorrectReads, push.CorrectReads)
	}
	if pull.Lookups != 18 || push.Lookups != 6 || pull.Writes != 2 || push.Writes != 12 {
		t.Fatalf("pull %+v push %+v", *pull, *push)
	}
	if pull.Lookups+pull.Writes != 20 || push.Lookups+push.Writes != 18 || push.LargestBurst != 7 {
		t.Fatalf("totals: %d and %d, burst %d", pull.Lookups+pull.Writes, push.Lookups+push.Writes, push.LargestBurst)
	}
}

func TestExampleIsTheSameOnEveryRun(t *testing.T) {
	p := pattern{}
	first := p.Example()
	for i := 0; i < 3; i++ {
		if p.Example() != first {
			t.Fatalf("run %d differs", i)
		}
	}
}
