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

// fakeNet records every send and delivers nothing: a test calls the receiving node itself.
type fakeNet struct{ sends []sent }

func (n *fakeNet) AddNode(string, sim.Handler) {}

func (n *fakeNet) Send(from, to string, msg any) { n.sends = append(n.sends, sent{from, to, msg}) }

// to lists the messages of one type sent to a node.
func (n *fakeNet) to(dest string) []any {
	var out []any
	for _, s := range n.sends {
		if s.to == dest {
			out = append(out, s.msg)
		}
	}
	return out
}

type timer struct {
	at int64
	fn func()
}

type fakeClock struct {
	now    int64
	timers []timer
}

func (c *fakeClock) Now() int64 { return c.now }

func (c *fakeClock) After(_ string, ms int64, fn func()) {
	c.timers = append(c.timers, timer{c.now + ms, fn})
}

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

type fakeRecorder struct{ results []string }

func (r *fakeRecorder) Result(node, name, data string) {
	r.results = append(r.results, node+" "+name+" "+data)
}

type rig struct {
	net   *fakeNet
	clock *fakeClock
	mark  *fakeMarker
	rec   *fakeRecorder
	out   *Outcome
}

func newRig() *rig {
	return &rig{net: &fakeNet{}, clock: &fakeClock{}, mark: &fakeMarker{}, rec: &fakeRecorder{},
		out: &Outcome{marked: map[string]bool{}}}
}

func (r *rig) node(name string, cfg Config) *node {
	e := env{net: r.net, clock: r.clock, mark: r.mark, rec: r.rec, draw: func(string, int64, int64) int64 { return electionLoMs }}
	return newNode(name, e, cfg, r.out)
}

var raft = Config{Consensus: true}

func TestSilentNodeWithoutConsensusNamesItselfLeader(t *testing.T) {
	r := newRig()
	n := r.node("n1", Config{})
	n.onTimeout()
	if n.role != leader || n.term != 0 || len(r.out.leaders) != 1 {
		t.Fatalf("role %v term %d leaders %v", n.role, n.term, r.out.leaders)
	}
	if len(r.net.sends) != 4 {
		t.Fatalf("a new leader sent %d messages, want an append to each of 4 peers", len(r.net.sends))
	}
}

func TestSilentNodeWithConsensusStartsAnElectionAndWaitsForVotes(t *testing.T) {
	r := newRig()
	n := r.node("n1", raft)
	n.onTimeout()
	if n.role != candidate || n.term != 1 || n.votedFor != "n1" || len(r.out.leaders) != 0 {
		t.Fatalf("role %v term %d votedFor %q", n.role, n.term, n.votedFor)
	}
	asks := 0
	for _, s := range r.net.sends {
		if v, ok := s.msg.(voteReq); ok && v.Term == 1 && v.Candidate == "n1" {
			asks++
		}
	}
	if asks != 4 {
		t.Fatalf("vote requests: %d", asks)
	}
}

func TestLeaderNeedsAMajorityOfVotes(t *testing.T) {
	r := newRig()
	n := r.node("n1", raft)
	n.onTimeout()
	n.onVoteResp(voteResp{Term: 1, Granted: true})
	n.onVoteResp(voteResp{Term: 1, Granted: false})
	if n.role != candidate {
		t.Fatal("two votes of five made a leader")
	}
	n.onVoteResp(voteResp{Term: 1, Granted: true})
	if n.role != leader || len(n.log) != 1 || n.log[0] != (entry{Term: 1}) {
		t.Fatalf("role %v log %v after three votes", n.role, n.log)
	}
}

func TestVoteForAnOlderTermIsRefused(t *testing.T) {
	r := newRig()
	n := r.node("n2", raft)
	n.term = 3
	n.onVoteReq("n1", voteReq{Term: 2, Candidate: "n1"})
	got := r.net.to("n1")[0].(voteResp)
	if got.Granted || got.Term != 3 {
		t.Fatalf("%+v", got)
	}
}

func TestANodeVotesOncePerTerm(t *testing.T) {
	r := newRig()
	n := r.node("n3", raft)
	n.onVoteReq("n1", voteReq{Term: 1, Candidate: "n1"})
	n.onVoteReq("n2", voteReq{Term: 1, Candidate: "n2"})
	n.onVoteReq("n1", voteReq{Term: 1, Candidate: "n1"})
	var granted []bool
	for _, m := range append(r.net.to("n1"), r.net.to("n2")...) {
		granted = append(granted, m.(voteResp).Granted)
	}
	if !slices.Equal(granted, []bool{true, true, false}) {
		t.Fatalf("grants to n1, n1 again, n2: %v", granted)
	}
}

func TestVoteIsRefusedToACandidateWithAnOlderLog(t *testing.T) {
	r := newRig()
	n := r.node("n3", raft)
	n.log = []entry{{Term: 2, Value: "red"}}
	n.onVoteReq("n1", voteReq{Term: 3, Candidate: "n1", LastIndex: 5, LastTerm: 1})
	if r.net.to("n1")[0].(voteResp).Granted {
		t.Fatal("a vote went to a candidate whose last entry has an older term")
	}
	n.onVoteReq("n2", voteReq{Term: 3, Candidate: "n2", LastIndex: 1, LastTerm: 2})
	if !r.net.to("n2")[0].(voteResp).Granted {
		t.Fatal("a candidate with an equal log was refused")
	}
}

func TestAppendFromAnOlderTermIsRefusedAndChangesNothing(t *testing.T) {
	r := newRig()
	n := r.node("n3", raft)
	n.term, n.log = 3, []entry{{Term: 3, Value: "blue"}}
	n.onAppend("n1", appendReq{Term: 2, Leader: "n1", Log: []entry{{Term: 2, Value: "red"}}})
	got := r.net.to("n1")[0].(appendResp)
	if got.OK || got.Term != 3 || n.log[0].Value != "blue" {
		t.Fatalf("%+v log %v", got, n.log)
	}
}

func TestNewerTermDeposesALeaderAndReplacesItsConflictingEntries(t *testing.T) {
	r := newRig()
	n := r.node("n1", raft)
	n.term = 1
	n.becomeLeader()
	n.log = append(n.log, entry{Term: 1, Value: "red"}) // the no-op, then a value no majority holds
	n.onAppend("n3", appendReq{Term: 2, Leader: "n3", Log: []entry{{Term: 1}, {Term: 2}, {Term: 2, Value: "blue"}}})
	if n.role != follower || n.term != 2 || len(r.out.leaders) != 0 {
		t.Fatalf("role %v term %d leaders %v", n.role, n.term, r.out.leaders)
	}
	if !slices.Equal(n.log, []entry{{Term: 1}, {Term: 2}, {Term: 2, Value: "blue"}}) {
		t.Fatalf("log %v", n.log)
	}
}

func TestFirstAppendOfATermCutsEntriesBeyondTheLeadersLog(t *testing.T) {
	r := newRig()
	n := r.node("n3", raft)
	n.log = []entry{{Term: 1}, {Term: 1, Value: "red"}, {Term: 1, Value: "green"}}
	n.onAppend("n1", appendReq{Term: 2, Leader: "n1", Log: []entry{{Term: 1}}})
	if !slices.Equal(n.log, []entry{{Term: 1}}) {
		t.Fatalf("log %v, want it cut to the leader's one entry", n.log)
	}
	if got := r.net.to("n1")[0].(appendResp); got.Match != 1 {
		t.Fatalf("the follower claimed %d entries, want 1", got.Match)
	}
}

func TestLateShorterAppendOfTheSameTermCutsNothing(t *testing.T) {
	r := newRig()
	n := r.node("n3", raft)
	n.onAppend("n1", appendReq{Term: 2, Leader: "n1", Log: []entry{{Term: 1}, {Term: 2, Value: "red"}}})
	n.onAppend("n1", appendReq{Term: 2, Leader: "n1", Log: []entry{{Term: 1}}}) // an older copy arriving late
	if len(n.log) != 2 {
		t.Fatalf("a late copy cut the log to %v", n.log)
	}
}

// leaderWithLog is a node that has become leader, in term 2 with consensus, and holds the given log.
func leaderWithLog(r *rig, cfg Config, log []entry) *node {
	n := r.node("n1", cfg)
	if cfg.Consensus {
		n.term = 2
	}
	n.becomeLeader()
	n.log = log
	n.commit = 0
	return n
}

func TestCommitNeedsAMajorityHoldingAnEntryOfTheLeadersOwnTerm(t *testing.T) {
	r := newRig()
	n := leaderWithLog(r, raft, []entry{{Term: 2}})
	n.onAppendResp("n2", appendResp{Term: 2, OK: true, Match: 1})
	if n.commit != 0 {
		t.Fatalf("committed with 2 of 5 holding the entry")
	}
	n.onAppendResp("n3", appendResp{Term: 2, OK: true, Match: 1})
	if n.commit != 1 || len(r.out.Commits) != 0 && r.out.Commits[0].Slot != 1 {
		t.Fatalf("commit %d with 3 of 5", n.commit)
	}
}

func TestEntriesOfAnEarlierTermCommitOnlyBehindOneOfTheCurrentTerm(t *testing.T) {
	r := newRig()
	n := leaderWithLog(r, raft, []entry{{Term: 1, Value: "red"}})
	for _, p := range []string{"n2", "n3", "n4"} {
		n.onAppendResp(p, appendResp{Term: 2, OK: true, Match: 1})
	}
	if n.commit != 0 {
		t.Fatal("an entry of an earlier term committed by counting copies")
	}
	n.log = append(n.log, entry{Term: 2})
	for _, p := range []string{"n2", "n3"} {
		n.onAppendResp(p, appendResp{Term: 2, OK: true, Match: 2})
	}
	if n.commit != 2 || len(r.out.Commits) != 2 || r.out.Commits[0] != (Commit{Slot: 1, Value: "red", By: "n1"}) {
		t.Fatalf("commit %d, commits %+v", n.commit, r.out.Commits)
	}
}

func TestResponseFromAnOlderTermIsIgnored(t *testing.T) {
	r := newRig()
	n := leaderWithLog(r, raft, []entry{{Term: 2}})
	n.onAppendResp("n2", appendResp{Term: 1, OK: true, Match: 1})
	n.onAppendResp("n3", appendResp{Term: 1, OK: true, Match: 1})
	if n.commit != 0 || n.match["n2"] != 0 {
		t.Fatal("a response to an earlier term counted")
	}
}

func TestWithoutConsensusALeaderThatHearsNobodyCommitsAlone(t *testing.T) {
	r := newRig()
	n := leaderWithLog(r, Config{}, nil)
	r.clock.now = aliveMs + 1
	n.onRequest("client-a", request{Value: "red"})
	if n.commit != 1 || len(r.out.Commits) != 1 || r.out.Commits[0].Value != "red" {
		t.Fatalf("commit %d, commits %+v", n.commit, r.out.Commits)
	}
}

func TestWithoutConsensusALeaderWaitsForEveryNodeItHearsFrom(t *testing.T) {
	r := newRig()
	n := leaderWithLog(r, Config{}, nil)
	r.clock.now = 50
	n.heard["n2"] = 40 // n2 answered lately and every other peer has been silent for 50 ms
	n.onRequest("client-a", request{Value: "red"})
	if n.commit != 0 {
		t.Fatal("committed before the nodes it hears from had stored the value")
	}
	n.onAppendResp("n2", appendResp{OK: true, Match: 1})
	if n.commit != 0 {
		t.Fatal("committed while other nodes it still counts as alive had not stored it")
	}
	for _, p := range []string{"n3", "n4", "n5"} {
		n.onAppendResp(p, appendResp{OK: true, Match: 1})
	}
	if n.commit != 1 {
		t.Fatalf("commit %d after every peer stored the value", n.commit)
	}
}

func TestRequestIsAppendedOnceAndAnsweredWhenAlreadyCommitted(t *testing.T) {
	r := newRig()
	n := leaderWithLog(r, raft, []entry{{Term: 2}, {Term: 2, Value: "red"}})
	n.commit = 2
	n.onRequest("client-a", request{Value: "red"})
	if len(n.log) != 2 {
		t.Fatalf("a repeated request grew the log to %v", n.log)
	}
	if got := r.net.to("client-a"); len(got) != 1 || got[0] != (committed{Slot: 2, Value: "red"}) {
		t.Fatalf("answers %v", got)
	}
}

func TestFollowerIgnoresClientRequests(t *testing.T) {
	r := newRig()
	n := r.node("n2", raft)
	n.onRequest("client-a", request{Value: "red"})
	if len(n.log) != 0 || len(r.net.sends) != 0 {
		t.Fatal("a follower acted on a client request")
	}
}

func TestClientAsksAgainUntilToldItIsCommitted(t *testing.T) {
	r := newRig()
	c := &client{env: env{net: r.net, clock: r.clock}, name: "client-a", value: "red", out: r.out}
	c.send()
	if len(r.net.sends) != 5 || len(r.clock.timers) != 1 {
		t.Fatalf("first try: %d sends, %d timers", len(r.net.sends), len(r.clock.timers))
	}
	c.Receive("n3", committed{Slot: 4, Value: "red"})
	r.clock.timers[0].fn()
	if len(r.net.sends) != 5 || len(r.out.Acks) != 1 || r.out.Acks[0].Slot != 4 {
		t.Fatalf("after the answer: %d sends, acks %+v", len(r.net.sends), r.out.Acks)
	}
}

func TestClientGivesUpAfterItsTries(t *testing.T) {
	r := newRig()
	c := &client{env: env{net: r.net, clock: r.clock}, name: "client-b", value: "blue", out: r.out}
	for i := 0; i < maxTries+3; i++ {
		c.send()
	}
	if c.tries != maxTries {
		t.Fatalf("tries %d, want %d", c.tries, maxTries)
	}
}

func TestTimeWithNoReachingLeaderCountsOnlyWhileNoLeaderHearsAMajority(t *testing.T) {
	o := &Outcome{marked: map[string]bool{}}
	o.setReach("n1", true, 150)  // 150 ms with no leader at the start
	o.setReach("n3", true, 400)  // two leaders at once is not a gap
	o.setReach("n1", false, 500) // n3 still reaches a majority
	o.setReach("n3", false, 600) // gap begins
	o.setReach("n3", false, 650) // saying it again changes nothing
	o.setReach("n2", true, 700)  // 100 ms
	o.Finish(900)
	if o.NoLeaderMs != 250 {
		t.Fatalf("no-leader time %d, want 250", o.NoLeaderMs)
	}
	o.setReach("n2", false, 950)
	o.Finish(1000)
	if o.NoLeaderMs != 300 {
		t.Fatalf("no-leader time %d after the last leader left, want 300", o.NoLeaderMs)
	}
}

func TestStrandedLeaderDoesNotCountAsALeader(t *testing.T) {
	r := newRig()
	n := leaderWithLog(r, raft, []entry{{Term: 2}})
	if len(r.out.reaching) != 1 || len(r.out.leaders) != 1 {
		t.Fatalf("a new leader that has just won: reaching %v", r.out.reaching)
	}
	r.clock.now = aliveMs + 1 // nobody has answered since it won
	n.refreshReach()
	if len(r.out.reaching) != 0 || len(r.out.leaders) != 1 || n.role != leader {
		t.Fatalf("stranded leader: reaching %v, leaders %v", r.out.reaching, r.out.leaders)
	}
	n.onAppendResp("n2", appendResp{Term: 2, OK: true, Match: 1})
	if len(r.out.reaching) != 0 {
		t.Fatal("one peer answering made a majority of five")
	}
	n.onAppendResp("n3", appendResp{Term: 2, OK: true, Match: 1})
	if len(r.out.reaching) != 1 {
		t.Fatal("two peers and the leader are a majority and did not count")
	}
}

func TestSplitFaultsCutEveryLinkAcrossTheSplitAndEachClientFromTheFarSide(t *testing.T) {
	fs := SplitFaults([]string{"n1", "n2"}, true, false, 10, 20)
	if len(fs) != 6+3+2 {
		t.Fatalf("%d faults, want 6 node links and 5 client links", len(fs))
	}
	cut := func(a, b string) bool {
		for _, f := range fs {
			if f.A == a && f.B == b {
				return true
			}
		}
		return false
	}
	if !cut("n1", "n3") || !cut("n2", "n5") || cut("n1", "n2") || cut("n3", "n4") {
		t.Fatal("node links are wrong")
	}
	if !cut("client-a", "n4") || cut("client-a", "n1") || !cut("client-b", "n1") || cut("client-b", "n4") {
		t.Fatal("client links are wrong")
	}
}

func TestSimulatedWorldBothSidesCommitWithoutVotesAndOnlyTheMajorityWith(t *testing.T) {
	without, _ := Scenario(exampleSeed, Config{})
	if conflictSlot(*without) != 1 {
		t.Fatalf("without votes: commits %+v", without.Commits)
	}
	with, _ := Scenario(exampleSeed, raft)
	if conflictSlot(*with) != 0 || len(with.Acks) != 2 {
		t.Fatalf("with votes: commits %+v acks %+v", with.Commits, with.Acks)
	}
	for _, c := range with.Commits {
		if c.Value != "" && c.By != "n3" {
			t.Errorf("%+v: only n3, the leader on the side of three, should have committed", c)
		}
	}
}
