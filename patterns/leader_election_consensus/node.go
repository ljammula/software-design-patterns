package main

import "strconv"

type role int

const (
	follower role = iota
	candidate
	leader
)

// node is one member of the cluster: a follower until its timer runs out, and then a leader or a
// candidate depending on the design.
type node struct {
	env
	name  string
	peers []string
	cfg   Config
	out   *Outcome

	term     int64
	votedFor string
	role     role
	log      []entry
	votes    int

	timerGen   int64 // a timer fires only if no later one was set since
	beatGen    int64
	appendTerm int64 // the highest term of a leader whose log this node has taken

	match  map[string]int64 // leader: how much of its log each peer holds
	heard  map[string]int64 // leader: when each peer last answered
	commit int64            // leader: how much of its log it has declared committed
	askers map[string]string
}

func newNode(name string, e env, cfg Config, out *Outcome) *node {
	var peers []string
	for _, p := range nodeNames {
		if p != name {
			peers = append(peers, p)
		}
	}
	return &node{env: e, name: name, peers: peers, cfg: cfg, out: out, askers: map[string]string{}}
}

func (n *node) majority() int { return (len(n.peers)+1)/2 + 1 }

func (n *node) Receive(from string, msg any) {
	switch m := msg.(type) {
	case voteReq:
		n.onVoteReq(from, m)
	case voteResp:
		n.onVoteResp(m)
	case appendReq:
		n.onAppend(from, m)
	case appendResp:
		n.onAppendResp(from, m)
	case request:
		n.onRequest(from, m)
	}
}

// resetTimer starts a new election timer of a drawn length and cancels the old one.
func (n *node) resetTimer() {
	n.timerGen++
	gen := n.timerGen
	ms := n.draw(n.name, electionLoMs, electionHiMs)
	n.clock.After(n.name, ms, func() {
		if gen == n.timerGen {
			n.onTimeout()
		}
	})
}

// stepDown makes the node a follower, taking a newer term if the message carried one.
func (n *node) stepDown(term int64) {
	if term > n.term {
		n.term, n.votedFor = term, ""
	}
	wasLeader := n.role == leader
	n.role = follower
	if !wasLeader {
		return
	}
	n.out.setLeader(n.name, false)
	n.out.setReach(n.name, false, n.clock.Now())
	n.rec.Result(n.name, "step down", "heard term "+strconv.FormatInt(term, 10))
	if n.out.first("stepped_down") {
		n.mark.Mark(n.name, "stepped_down")
	}
	n.resetTimer()
}

func (n *node) send(to string, msg any) { n.net.Send(n.name, to, msg) }
