package main

import (
	"slices"
	"strconv"
)

// beat sends the leader's log to every peer and schedules the next round, until the node stops leading.
func (n *node) beat(gen int64) {
	if n.role != leader || gen != n.beatGen {
		return
	}
	n.refreshReach()
	n.sendAppends()
	n.advanceCommit()
	n.clock.After(n.name, heartbeatMs, func() { n.beat(gen) })
}

func (n *node) sendAppends() {
	for _, p := range n.peers {
		n.send(p, appendReq{Term: n.term, Leader: n.name, Log: slices.Clone(n.log)})
	}
}

// onAppend takes the sender as leader unless its term is older than the node's own, and makes the node's
// log agree with the sender's: a differing entry and everything after it is replaced. The first append of a
// leader's term also cuts off entries beyond the leader's log; a later, shorter append of the same term
// may only be a late copy of an older one, so it cuts nothing.
func (n *node) onAppend(from string, m appendReq) {
	if m.Term < n.term {
		n.send(from, appendResp{Term: n.term})
		return
	}
	n.stepDown(m.Term)
	n.resetTimer()
	for i, e := range m.Log {
		if i < len(n.log) && n.log[i].Term != e.Term {
			n.log = n.log[:i]
		}
		if i >= len(n.log) {
			n.log = append(n.log, e)
		}
	}
	if m.Term > n.appendTerm {
		n.log = n.log[:min(len(n.log), len(m.Log))]
	}
	n.appendTerm = max(n.appendTerm, m.Term)
	n.send(from, appendResp{Term: n.term, OK: true, Match: int64(len(m.Log))})
}

func (n *node) onAppendResp(from string, m appendResp) {
	if m.Term > n.term {
		n.stepDown(m.Term)
		return
	}
	if n.role != leader || m.Term < n.term || !m.OK {
		return
	}
	n.heard[from] = n.clock.Now()
	n.match[from] = max(n.match[from], m.Match)
	n.refreshReach()
	n.advanceCommit()
}

// onRequest appends a client's value to the log once, and answers at once if it is already committed.
func (n *node) onRequest(from string, m request) {
	if n.role != leader {
		return
	}
	n.askers[m.Value] = from
	slot := n.slotOf(m.Value)
	if slot == 0 {
		n.log = append(n.log, entry{Term: n.term, Value: m.Value})
		n.sendAppends()
		n.advanceCommit()
		return
	}
	if slot <= n.commit {
		n.send(from, committed{Slot: slot, Value: m.Value})
	}
}

func (n *node) slotOf(value string) int64 {
	for i, e := range n.log {
		if e.Value == value {
			return int64(i + 1)
		}
	}
	return 0
}

// advanceCommit declares committed every slot the commit rule allows.
func (n *node) advanceCommit() {
	limit := n.aliveLimit()
	if n.cfg.Consensus {
		limit = n.majorityLimit()
	}
	for slot := n.commit + 1; slot <= limit; slot++ {
		n.recordCommit(slot)
	}
	n.commit = max(n.commit, limit)
}

// majorityLimit is the highest slot of the leader's own term that a majority holds. Earlier slots commit
// with it.
func (n *node) majorityLimit() int64 {
	for slot := int64(len(n.log)); slot > n.commit; slot-- {
		if n.log[slot-1].Term != n.term {
			break
		}
		stored := 1
		for _, p := range n.peers {
			if n.match[p] >= slot {
				stored++
			}
		}
		if stored >= n.majority() {
			return slot
		}
	}
	return n.commit
}

// aliveLimit is the highest slot that every peer heard from lately holds.
func (n *node) aliveLimit() int64 {
	limit := int64(len(n.log))
	for _, p := range n.peers {
		if n.clock.Now()-n.heard[p] <= aliveMs {
			limit = min(limit, n.match[p])
		}
	}
	return max(limit, n.commit)
}

// recordCommit notes the commit and tells the client that asked for the value.
func (n *node) recordCommit(slot int64) {
	e := n.log[slot-1]
	n.out.Commits = append(n.out.Commits, Commit{Slot: slot, Value: e.Value, By: n.name, At: n.clock.Now()})
	if e.Value == "" {
		return
	}
	n.rec.Result(n.name, "commit", "slot "+strconv.FormatInt(slot, 10)+" = "+e.Value)
	if n.out.first("committed") {
		n.mark.Mark(n.name, "committed")
	}
	if to, ok := n.askers[e.Value]; ok {
		n.send(to, committed{Slot: slot, Value: e.Value})
	}
}

// hearsMajority is true when the node and the peers that answered within aliveMs make up a majority.
func (n *node) hearsMajority() bool {
	heard := 1
	for _, p := range n.peers {
		if n.clock.Now()-n.heard[p] <= aliveMs {
			heard++
		}
	}
	return heard >= n.majority()
}

// refreshReach tells the outcome whether this node is a leader that can currently reach a majority.
func (n *node) refreshReach() {
	n.out.setReach(n.name, n.role == leader && n.hearsMajority(), n.clock.Now())
}
