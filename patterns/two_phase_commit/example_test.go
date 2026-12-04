package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// journal is the order in which sends and disk syncs happened.
type journal struct{ events []string }

func (j *journal) add(s string) { j.events = append(j.events, s) }

func (j *journal) index(s string) int { return slices.Index(j.events, s) }

// fakeNet delivers synchronously; a message to a node in down is lost.
type fakeNet struct {
	j        *journal
	names    []string
	handlers []sim.Handler
	down     []string
	sent     []any
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sent = append(n.sent, msg)
	n.j.add(label(msg) + " " + from + ">" + to)
	if slices.Contains(n.down, to) {
		return
	}
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

// label names a message by its role in the protocol, so a test can ask what came before what.
func label(msg any) string {
	switch msg.(type) {
	case voteMsg:
		return "vote"
	case decisionMsg:
		return "decision"
	}
	return "send"
}

// fakeDisk keeps one record page. Sync makes the buffered text durable; failWrites makes Write fail.
type fakeDisk struct {
	j          *journal
	name       string
	buffered   string
	durable    string
	failWrites bool
}

func (d *fakeDisk) Write(_ int64, data []byte) error {
	if d.failWrites {
		return sim.ErrCrashed
	}
	d.buffered = string(data)
	return nil
}

func (d *fakeDisk) Read(int64) ([]byte, bool, error) { return []byte(d.durable), d.durable != "", nil }

func (d *fakeDisk) Sync() error {
	d.durable = d.buffered
	d.j.add("sync " + d.name)
	return nil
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

type rig struct {
	net   *fakeNet
	clock *fakeClock
	mark  *fakeMarker
	j     *journal
	disks Disks
	out   *Outcome
	fd    [3]*fakeDisk
}

func newRig(cfg Config) *rig {
	j := &journal{}
	r := &rig{net: &fakeNet{j: j}, clock: &fakeClock{}, mark: &fakeMarker{}, j: j}
	for i, n := range []string{deskNode, roadsNode, parksNode} {
		r.fd[i] = &fakeDisk{j: j, name: n}
	}
	r.disks = Disks{Desk: r.fd[0], Roads: r.fd[1], Parks: r.fd[2]}
	r.out = Run(r.net, r.clock, r.mark, cfg, r.disks)
	return r
}

func (r *rig) handler(name string) sim.Handler {
	return r.net.handlers[slices.Index(r.net.names, name)]
}

func TestTwoPhaseCommitsWhenBothOfficesVoteYes(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.clock.runUntil(10)
	if r.out.Final != [2]string{committed, committed} || !Correct(*r.out) {
		t.Fatalf("%+v", *r.out)
	}
	if !slices.Contains(r.mark.tags, "desk:prepare") || !slices.Contains(r.mark.tags, "desk:decided") {
		t.Fatalf("marks %v", r.mark.tags)
	}
}

func TestTheDecisionIsSyncedBeforeAnyoneIsTold(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.clock.runUntil(10)
	logged, told := r.j.index("sync desk"), r.j.index("decision desk>roads")
	if logged < 0 || told < 0 || logged > told {
		t.Fatalf("log sync at %d, decision sent at %d: %v", logged, told, r.j.events)
	}
}

func TestAnOfficePromisesDurablyBeforeItVotes(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.clock.runUntil(10)
	promised, voted := r.j.index("sync roads"), r.j.index("vote roads>desk")
	if promised < 0 || voted < 0 || promised > voted {
		t.Fatalf("promise synced at %d, vote sent at %d: %v", promised, voted, r.j.events)
	}
}

func TestANoVoteAbortsAndIsTold(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	d := r.handler(deskNode).(*desk)
	d.decided = ""
	d.Receive(parksNode, voteMsg{Yes: false})
	if d.decided != decideAbort || r.fd[0].durable != decideAbort {
		t.Fatalf("decided %q, log %q", d.decided, r.fd[0].durable)
	}
}

func TestLateVotesAbort(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.net.down = []string{roadsNode, parksNode} // nobody answers
	r.clock.runUntil(votePatience + 10)
	d := r.handler(deskNode).(*desk)
	if d.decided != decideAbort || r.fd[0].durable != decideAbort {
		t.Fatalf("decided %q, log %q", d.decided, r.fd[0].durable)
	}
}

func TestAfterACrashALoggedCommitIsToldAgain(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.fd[0].durable = decideCommit
	d := r.handler(deskNode).(*desk)
	d.Restart()
	var told []any
	for _, m := range r.net.sent {
		if dm, ok := m.(decisionMsg); ok {
			told = append(told, dm)
		}
	}
	if len(told) != 2 || told[0] != (decisionMsg{Commit: true}) || !slices.Contains(r.mark.tags, "desk:recovered") {
		t.Fatalf("sent %v marks %v", told, r.mark.tags)
	}
}

func TestAfterACrashWithNoLoggedDecisionTheDeskAborts(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	d := r.handler(deskNode).(*desk)
	d.Restart()
	if d.decided != decideAbort || r.fd[0].durable != decideAbort {
		t.Fatalf("decided %q, log %q", d.decided, r.fd[0].durable)
	}
	if r.out.Final != [2]string{aborted, aborted} {
		t.Fatalf("offices ended %v", r.out.Final)
	}
}

func TestAPreparedOfficeAsksTheDeskAfterARestart(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.net.down = []string{deskNode}
	r.fd[1].durable = prepared
	o := r.handler(roadsNode).(*office)
	o.Restart()
	if !slices.Contains(r.mark.tags, "roads:recovered") || !slices.ContainsFunc(r.net.sent, func(m any) bool { return m == inquireMsg{} }) {
		t.Fatalf("sent %v", r.net.sent)
	}
	r.net.down = nil
	r.handler(deskNode).(*desk).decided = decideCommit
	r.clock.runUntil(resendMs)
	if o.state != committed || r.out.Final[0] != committed {
		t.Fatalf("office %q, outcome %v", o.state, r.out.Final)
	}
}

func TestAnOfficeThatCannotLogDoesNotVote(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.fd[1].failWrites = true
	r.clock.runUntil(10)
	if slices.Contains(r.j.events, "vote roads>desk") {
		t.Fatalf("roads voted without a durable promise: %v", r.j.events)
	}
}

func TestWithoutAProtocolTheOfficesAreToldInTurn(t *testing.T) {
	r := newRig(Config{})
	r.clock.runUntil(10)
	if r.out.Final != [2]string{committed, committed} {
		t.Fatalf("%+v", *r.out)
	}
	if r.j.index("send desk>roads") < 0 || r.j.index("send desk>roads") > r.j.index("send desk>parks") {
		t.Fatalf("order %v", r.j.events)
	}
}

func TestWithoutAProtocolTheSecondOfficeIsNeverToldIfTheFirstAnswerIsLost(t *testing.T) {
	r := newRig(Config{})
	r.net.down = []string{deskNode} // roads' answer goes to a crashed desk
	r.clock.runUntil(10)
	if r.out.Final != [2]string{committed, ""} || Correct(*r.out) {
		t.Fatalf("%+v", *r.out)
	}
}

func TestSimulatedWorldSplitsWithoutAProtocolAndAgreesWithTwoPhaseCommit(t *testing.T) {
	without, _ := Scenario(exampleSeed, Config{})
	if without.Final != [2]string{committed, ""} || Correct(*without) {
		t.Fatalf("without: %+v", *without)
	}
	with, _ := Scenario(exampleSeed, Config{TwoPhase: true})
	if with.Final != [2]string{aborted, aborted} || !Correct(*with) {
		t.Fatalf("with: %+v", *with)
	}
	if BlockedMs(*with, runUntilMs) == 0 {
		t.Fatal("the offices were never blocked in the crash scenario")
	}
}

func TestARestartedPreparedOfficeSendsItsYesVoteAgain(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.net.down = []string{deskNode}
	r.fd[1].durable = prepared
	r.handler(roadsNode).(*office).Restart()
	if !slices.Contains(r.net.sent, any(voteMsg{Yes: true})) {
		t.Fatalf("no vote after restart: %v", r.net.sent)
	}
}

func TestAShortOfficeCrashStillLetsTheDeskCommit(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.net.down = []string{roadsNode}
	r.clock.runUntil(5) // roads is down, so its prepare is lost; parks votes yes
	r.net.down = nil
	r.fd[1].durable = prepared
	r.handler(roadsNode).(*office).Restart()
	r.clock.runUntil(votePatience - 1)
	if r.out.Final != [2]string{committed, committed} {
		t.Fatalf("outcome %v", r.out.Final)
	}
}

func TestTheRecoveryAbortIsRetriedUntilItIsWritten(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	d := r.handler(deskNode).(*desk)
	r.clock.timers = nil // the desk's first step never ran: only the restart acts
	r.fd[0].failWrites = true
	d.Restart()
	if d.decided != "" {
		t.Fatalf("decided %q with a failing disk", d.decided)
	}
	r.fd[0].failWrites = false
	r.clock.runUntil(r.clock.now + 2*resendMs)
	if d.decided != decideAbort || r.fd[0].durable != decideAbort {
		t.Fatalf("decided %q, log %q", d.decided, r.fd[0].durable)
	}
}

func TestAnInquiryAfterADeskRestartIsAnswered(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	d := r.handler(deskNode).(*desk)
	r.clock.timers = nil // the desk's first step never ran: only the restart acts
	r.fd[0].failWrites = true
	d.Restart()
	r.fd[0].failWrites = false
	r.net.sent = nil
	d.Receive(roadsNode, inquireMsg{})
	if !slices.Contains(r.net.sent, any(decisionMsg{Commit: false})) {
		t.Fatalf("inquiry unanswered: %v", r.net.sent)
	}
}

func TestVotesDuringARecoveryAbortCannotCommit(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	d := r.handler(deskNode).(*desk)
	r.clock.timers = nil // the desk's first step never ran: only the restart acts
	r.fd[0].failWrites = true
	d.Restart()
	r.fd[0].failWrites = false
	d.Receive(roadsNode, voteMsg{Yes: true})
	d.Receive(parksNode, voteMsg{Yes: true})
	if d.decided == decideCommit {
		t.Fatal("the desk committed while recovering with no logged decision")
	}
}

func TestARestartedOfficeRestoresItsDecisionFromTheLog(t *testing.T) {
	r := newRig(Config{TwoPhase: true})
	r.net.down = []string{deskNode}
	r.fd[1].durable = committed
	r.clock.now = 77
	r.handler(roadsNode).(*office).Restart()
	if r.out.Final[0] != committed || r.out.DecidedAt[0] != 77 {
		t.Fatalf("final %v decidedAt %v", r.out.Final, r.out.DecidedAt)
	}
}
