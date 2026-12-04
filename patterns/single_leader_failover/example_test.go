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

// fakeNet delivers synchronously and records every send; sends to silent nodes are lost.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	silent   []string
	sends    []sent
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sends = append(n.sends, sent{from, to, msg})
	if slices.Contains(n.silent, to) {
		return
	}
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

func (n *fakeNet) deliver(from, to string, msg any) {
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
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
			return
		}
		next := c.timers[0]
		c.timers = c.timers[1:]
		c.now = next.at
		next.fn()
	}
}

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func setup(cfg Config, silent ...string) (*Outcome, *fakeNet, *fakeClock, *fakeMarker) {
	n, c, m := &fakeNet{silent: silent}, &fakeClock{}, &fakeMarker{}
	return Run(n, c, m, cfg, []int64{10}), n, c, m
}

func count[T any](n *fakeNet) int {
	k := 0
	for _, s := range n.sends {
		if _, ok := s.msg.(T); ok {
			k++
		}
	}
	return k
}

func TestAsynchronousLeaderAcknowledgesBeforeAnyFollowerHasTheJob(t *testing.T) {
	out, n, c, _ := setup(Config{}, eastDesk, westDesk)
	c.runUntil(10)
	if len(out.Acked) != 1 || count[replicate](n) != 2 {
		t.Fatalf("acked %v with followers silent, replicate sends %d", out.Acked, count[replicate](n))
	}
}

func TestSemiSynchronousLeaderWaitsForOneFollower(t *testing.T) {
	out, _, c, _ := setup(Config{AckAfterFollower: true}, eastDesk, westDesk)
	c.runUntil(100)
	if len(out.Acked) != 0 {
		t.Fatalf("acknowledged with no follower holding the job: %v", out.Acked)
	}
	out, _, c, _ = setup(Config{AckAfterFollower: true}, eastDesk)
	c.runUntil(100)
	if !slices.Equal(out.Acked, []int64{1}) {
		t.Fatalf("one follower holds the job but the client heard %v", out.Acked)
	}
}

func TestSecondFollowerAckDoesNotAcknowledgeAgain(t *testing.T) {
	out, _, c, _ := setup(Config{AckAfterFollower: true})
	c.runUntil(100)
	if len(out.Acked) != 1 {
		t.Fatalf("acknowledged %d times with both followers answering", len(out.Acked))
	}
}

func TestFollowerStoresAJobOnlyAfterEveryEarlierOne(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	Run(n, c, m, Config{AckAfterFollower: true}, nil)
	n.deliver(mainDesk, eastDesk, replicate{Epoch: 1, Seq: 2, Value: "job-2"})
	if count[replicaAck](n) != 0 {
		t.Fatal("follower acknowledged job 2 while job 1 was missing")
	}
	n.deliver(mainDesk, eastDesk, replicate{Epoch: 1, Seq: 1, Value: "job-1"})
	acks := []int64{}
	for _, s := range n.sends {
		if a, ok := s.msg.(replicaAck); ok {
			acks = append(acks, a.Seq)
		}
	}
	if !slices.Equal(acks, []int64{1, 2}) {
		t.Fatalf("acks %v, want 1 then 2", acks)
	}
	n.deliver(managerNode, eastDesk, logQuery{})
	last := n.sends[len(n.sends)-1].msg
	if last != (logReport{Len: 2}) {
		t.Fatalf("report %v, want 2 jobs", last)
	}
}

func TestCopyFromAnOlderLeadershipIsIgnored(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	Run(n, c, m, Config{}, nil)
	n.deliver(managerNode, eastDesk, announce{Epoch: 2, Leader: westDesk})
	n.deliver(mainDesk, eastDesk, replicate{Epoch: 1, Seq: 1, Value: "job-1"})
	n.deliver(managerNode, eastDesk, logQuery{})
	if last := n.sends[len(n.sends)-1].msg; last != (logReport{Len: 0}) {
		t.Fatalf("a copy from epoch 1 was stored after epoch 2 began: %v", last)
	}
}

// managerAfterSilence runs the manager until it finds the leader silent and returns what it sent.
func managerAfterSilence(cfg Config) (*fakeNet, *manager) {
	n, c, mk := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	m := &manager{net: n, clock: c, mark: mk, cfg: cfg}
	n.AddNode(managerNode, m)
	n.AddNode(eastDesk, &sink{})
	n.AddNode(westDesk, &sink{})
	n.AddNode(clientNode, &sink{})
	c.now = silenceMs + 1
	m.tick()
	return n, m
}

type sink struct{}

func (*sink) Receive(string, any) {}

func promoted(n *fakeNet) string {
	for _, s := range n.sends {
		if a, ok := s.msg.(announce); ok {
			return a.Leader
		}
	}
	return ""
}

func TestManagerWaitsForSilenceBeforeAskingFollowers(t *testing.T) {
	n, c, mk := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	m := &manager{net: n, clock: c, mark: mk}
	n.AddNode(managerNode, m)
	n.AddNode(eastDesk, &sink{})
	n.AddNode(westDesk, &sink{})
	c.now = silenceMs
	m.tick()
	if m.failed || count[logQuery](n) != 0 {
		t.Fatal("manager gave up on a leader that was silent for exactly the limit")
	}
	c.now = silenceMs + 1
	m.tick()
	if !m.failed {
		t.Fatal("manager kept waiting past the limit")
	}
}

func TestNaiveManagerPromotesTheFirstAnswer(t *testing.T) {
	n, m := managerAfterSilence(Config{})
	m.Receive(eastDesk, logReport{Len: 0})
	m.Receive(westDesk, logReport{Len: 3})
	if got := promoted(n); got != eastDesk {
		t.Fatalf("promoted %q, want the first answer, east", got)
	}
	if count[announce](n) != 3 {
		t.Fatalf("announcements: %d, want one to each follower and the client", count[announce](n))
	}
}

func TestSafeManagerWaitsForBothAndPromotesTheLongest(t *testing.T) {
	n, m := managerAfterSilence(Config{PromoteLongest: true})
	m.Receive(eastDesk, logReport{Len: 0})
	if promoted(n) != "" {
		t.Fatal("promoted before the second follower answered")
	}
	m.Receive(westDesk, logReport{Len: 3})
	if got := promoted(n); got != westDesk {
		t.Fatalf("promoted %q, want west with the longer log", got)
	}
}

func TestSafeManagerBreaksATieByName(t *testing.T) {
	n, m := managerAfterSilence(Config{PromoteLongest: true})
	m.Receive(westDesk, logReport{Len: 2})
	m.Receive(eastDesk, logReport{Len: 2})
	if got := promoted(n); got != eastDesk {
		t.Fatalf("promoted %q on a tie, want east", got)
	}
}

func TestClientListsAcknowledgedJobsTheLeaderLacks(t *testing.T) {
	out := &Outcome{Acked: []int64{1, 2, 3}}
	c := &client{mark: &fakeMarker{}, out: out}
	c.verify([]string{"job-1", "job-3"})
	if !out.Checked || !slices.Equal(out.Lost, []int64{2}) {
		t.Fatalf("%+v", *out)
	}
}

func TestSimulatedWorldLosesJobsWithoutSafeguardsAndKeepsThemWith(t *testing.T) {
	without, _ := Scenario(exampleSeed, Config{})
	if !without.Checked || without.Leader != eastDesk || !slices.Equal(without.Lost, []int64{1, 2, 3}) {
		t.Fatalf("without: %+v", *without)
	}
	with, _ := Scenario(exampleSeed, Config{AckAfterFollower: true, PromoteLongest: true})
	if !with.Checked || with.Leader != westDesk || len(with.Lost) != 0 || !slices.Equal(with.Acked, []int64{1, 2, 3}) {
		t.Fatalf("with: %+v", *with)
	}
}

func TestEachSafeguardAloneIsNotEnough(t *testing.T) {
	// East is slow to receive copies and first to answer the manager.
	ackOnly, _ := Scenario(exampleSeed, Config{AckAfterFollower: true})
	if len(ackOnly.Lost) == 0 {
		t.Fatal("acknowledging after a follower held the job was enough with a naive promotion")
	}
	// Both back desks receive copies late: no follower holds a job when the manager asks.
	slowBoth := []sim.Fault{
		sim.Crash(mainDesk, exampleCrashMs, runUntilMs+1),
		sim.Delay(mainDesk, eastDesk, 0, runUntilMs, 250, 260),
		sim.Delay(mainDesk, westDesk, 0, runUntilMs, 250, 260),
	}
	run := func(cfg Config) *Outcome {
		w := sim.NewWorld(exampleSeed, sim.Options{Faults: slowBoth})
		out := Run(w, w, w.Log, cfg, exampleWrites)
		w.Run(runUntilMs)
		return out
	}
	if out := run(Config{PromoteLongest: true}); len(out.Lost) == 0 {
		t.Fatal("promoting the longest log was enough with an asynchronous acknowledgement")
	}
	out := run(Config{AckAfterFollower: true, PromoteLongest: true})
	if !out.Checked || len(out.Lost) != 0 || len(out.Acked) != 0 {
		t.Fatalf("both safeguards with both followers slow: %+v", *out)
	}
}

func TestNewLeaderSendsItsWholeLogToTheOtherFollower(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	Run(n, c, m, Config{AckAfterFollower: true}, nil)
	for _, seq := range []int64{1, 2} {
		n.deliver(mainDesk, eastDesk, replicate{Epoch: 1, Seq: seq, Value: jobName(seq)})
	}
	n.deliver(mainDesk, westDesk, replicate{Epoch: 1, Seq: 1, Value: jobName(1)})
	n.deliver(managerNode, eastDesk, announce{Epoch: 2, Leader: eastDesk})
	n.deliver(managerNode, westDesk, announce{Epoch: 2, Leader: eastDesk})
	n.deliver(clientNode, eastDesk, writeReq{Seq: 5, Value: jobName(5)})
	n.deliver(managerNode, westDesk, logQuery{})
	if last := n.sends[len(n.sends)-1].msg; last != (logReport{Len: 3}) {
		t.Fatalf("west reports %v, want all 3 jobs after catch-up and the new write", last)
	}
	acked := false
	for _, s := range n.sends {
		if a, ok := s.msg.(writeAck); ok && a.Seq == 5 {
			acked = true
		}
	}
	if !acked {
		t.Fatal("job 5 written after the failover was never acknowledged")
	}
}

func TestJobAfterAnEarlyCrashIsAcknowledgedByTheNewLeader(t *testing.T) {
	w := sim.NewWorld(3, sim.Options{Faults: []sim.Fault{sim.Crash(mainDesk, 30, runUntilMs+1)}})
	out := Run(w, w, w.Log, Config{AckAfterFollower: true, PromoteLongest: true}, []int64{10, 35, 60, 85, 110})
	w.Run(runUntilMs)
	if !slices.Contains(out.Acked, 5) || !out.Checked || len(out.Lost) != 0 {
		t.Fatalf("acked %v lost %v", out.Acked, out.Lost)
	}
}
