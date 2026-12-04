package main

import "strconv"

// onTimeout is what a node does when it has heard no leader for a whole timeout.
func (n *node) onTimeout() {
	if n.role == leader {
		return
	}
	if !n.cfg.Consensus {
		n.becomeLeader()
		return
	}
	n.term++
	n.role, n.votedFor, n.votes = candidate, n.name, 1
	n.rec.Result(n.name, "candidate", "term "+strconv.FormatInt(n.term, 10))
	n.resetTimer()
	lastIndex, lastTerm := n.lastEntry()
	for _, p := range n.peers {
		n.send(p, voteReq{Term: n.term, Candidate: n.name, LastIndex: lastIndex, LastTerm: lastTerm})
	}
}

func (n *node) lastEntry() (index, term int64) {
	if len(n.log) == 0 {
		return 0, 0
	}
	return int64(len(n.log)), n.log[len(n.log)-1].Term
}

// onVoteReq grants a vote to at most one candidate a term, and only to one whose log is at least as
// new as its own. A request from an older term is refused.
func (n *node) onVoteReq(from string, m voteReq) {
	if m.Term > n.term {
		n.stepDown(m.Term)
	}
	grant := m.Term == n.term && (n.votedFor == "" || n.votedFor == m.Candidate) && n.logNoNewerThan(m)
	if grant {
		n.votedFor = m.Candidate
		n.resetTimer()
	}
	n.send(from, voteResp{Term: n.term, Granted: grant})
}

// logNoNewerThan is true when the candidate's last entry has a later term, or the same term and at least
// as many entries.
func (n *node) logNoNewerThan(m voteReq) bool {
	index, term := n.lastEntry()
	return m.LastTerm > term || (m.LastTerm == term && m.LastIndex >= index)
}

func (n *node) onVoteResp(m voteResp) {
	if m.Term > n.term {
		n.stepDown(m.Term)
		return
	}
	if n.role != candidate || m.Term != n.term || !m.Granted {
		return
	}
	n.votes++
	if n.votes >= n.majority() {
		n.becomeLeader()
	}
}

// becomeLeader takes the leader role. With consensus the leader first writes a no-op entry of its own
// term, so that entries from earlier terms can commit behind it.
func (n *node) becomeLeader() {
	now := n.clock.Now()
	n.role, n.timerGen = leader, n.timerGen+1
	n.match, n.heard, n.commit = map[string]int64{}, map[string]int64{}, 0
	for _, p := range n.peers {
		n.heard[p] = now
	}
	if n.cfg.Consensus {
		n.log = append(n.log, entry{Term: n.term})
	}
	n.out.setLeader(n.name, true)
	n.refreshReach()
	n.rec.Result(n.name, "leader", "term "+strconv.FormatInt(n.term, 10))
	if n.out.first("leader_elected") {
		n.mark.Mark(n.name, "leader_elected")
	}
	if len(n.out.leaders) == 2 && n.out.first("second_leader") {
		n.mark.Mark(n.name, "second_leader")
	}
	n.beatGen++
	n.beat(n.beatGen)
}
