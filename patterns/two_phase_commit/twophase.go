package main

// The arm with two-phase commit: prepare and vote, log the decision, tell, and recover from the log.

const (
	decideCommit = "commit"
	decideAbort  = "abort"
)

// desk is the coordinator. It keeps its decision on disk; everything else it holds in memory.
type desk struct {
	net     Net
	clock   Clock
	mark    Marker
	disk    Disk
	yes     [2]bool
	acked   [2]bool
	decided string // "", decideCommit or decideAbort
	// recovering is true after a restart that found no logged decision: the desk will abort, so it
	// takes no more votes.
	recovering bool
}

func (d *desk) start() {
	d.mark.Mark(deskNode, "prepare")
	for _, name := range officeNames {
		d.net.Send(deskNode, name, prepareMsg{})
	}
	d.clock.After(deskNode, votePatience, d.votesLate)
}

func (d *desk) Receive(from string, msg any) {
	i := officeIndex(from)
	switch m := msg.(type) {
	case voteMsg:
		d.onVote(i, m)
	case ackMsg:
		d.acked[i] = true
	case inquireMsg:
		d.onInquiry(from)
	}
}

// onInquiry answers an office that asks for the outcome. A desk that is still recovering with no
// logged decision tries to log its abort now, and the decision then goes out to the offices.
func (d *desk) onInquiry(from string) {
	if d.decided == "" && d.recovering {
		d.decide(decideAbort)
		return
	}
	if d.decided != "" {
		d.net.Send(deskNode, from, decisionMsg{Commit: d.decided == decideCommit})
	}
}

func (d *desk) onVote(i int, m voteMsg) {
	if d.decided != "" || d.recovering {
		return
	}
	if !m.Yes {
		d.decide(decideAbort)
		return
	}
	d.yes[i] = true
	if d.yes[0] && d.yes[1] {
		d.decide(decideCommit)
	}
}

// votesLate aborts when the votes did not all arrive in time.
func (d *desk) votesLate() {
	if d.decided == "" {
		d.decide(decideAbort)
	}
}

// decide logs the decision, and only after the log is synced tells the offices.
func (d *desk) decide(verdict string) {
	if err := put(d.disk, verdict); err != nil {
		return
	}
	d.decided = verdict
	d.mark.Mark(deskNode, "decided")
	d.tell()
}

// tell sends the decision to each office that has not acknowledged it, and repeats until all have.
func (d *desk) tell() {
	if d.acked[0] && d.acked[1] {
		return
	}
	for i, name := range officeNames {
		if !d.acked[i] {
			d.net.Send(deskNode, name, decisionMsg{Commit: d.decided == decideCommit})
		}
	}
	d.clock.After(deskNode, resendMs, d.tell)
}

// Restart reads the log after a crash. A logged decision is told again; with none logged, nobody can
// have been told to commit, so the desk decides to abort.
func (d *desk) Restart() {
	d.yes, d.acked, d.recovering = [2]bool{}, [2]bool{}, false
	verdict, err := get(d.disk)
	if err != nil {
		return // crashed again while reading; the next restart tries again
	}
	d.mark.Mark(deskNode, "recovered")
	d.decided = verdict
	if verdict == "" {
		d.recovering = true
		d.recoverAbort()
		return
	}
	d.tell()
}

// recoverAbort writes the recovery abort, and tries again after a pause until the write succeeds.
func (d *desk) recoverAbort() {
	if d.decided != "" {
		return
	}
	d.decide(decideAbort)
	if d.decided == "" {
		d.clock.After(deskNode, resendMs, d.recoverAbort)
	}
}

// office is a participant. It promises durably before it votes, and records the decision durably before it
// acknowledges.
type office struct {
	name  string
	net   Net
	clock Clock
	mark  Marker
	disk  Disk
	out   *Outcome
	state string // "", prepared, committed or aborted
}

func (o *office) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case prepareMsg:
		o.onPrepare()
	case decisionMsg:
		o.onDecision(m)
	}
}

func (o *office) onPrepare() {
	if o.state == "" {
		if err := put(o.disk, prepared); err != nil {
			return
		}
		o.state = prepared
		if i := officeIndex(o.name); o.out.PreparedAt[i] == 0 {
			o.out.PreparedAt[i] = o.clock.Now()
		}
	}
	if o.state == prepared {
		o.net.Send(o.name, deskNode, voteMsg{Yes: true})
	}
}

func (o *office) onDecision(m decisionMsg) {
	if o.state != committed && o.state != aborted {
		verdict := aborted
		if m.Commit {
			verdict = committed
		}
		if err := put(o.disk, verdict); err != nil {
			return
		}
		o.state = verdict
		i := officeIndex(o.name)
		o.out.Final[i], o.out.DecidedAt[i] = verdict, o.clock.Now()
		o.mark.Mark(o.name, "applied")
	}
	o.net.Send(o.name, deskNode, ackMsg{})
}

// Restart reloads the record and restores what it decided from it. An office that had promised and heard
// no decision repeats its yes vote and asks the desk until it answers: it cannot decide for itself.
func (o *office) Restart() {
	state, err := get(o.disk)
	if err != nil {
		return
	}
	o.state = state
	o.mark.Mark(o.name, "recovered")
	i := officeIndex(o.name)
	if (state == committed || state == aborted) && o.out.Final[i] == "" {
		o.out.Final[i], o.out.DecidedAt[i] = state, o.clock.Now()
	}
	if state == prepared {
		// The desk may be waiting on this vote: say yes again, then ask for the outcome.
		o.net.Send(o.name, deskNode, voteMsg{Yes: true})
		o.inquire()
	}
}

func (o *office) inquire() {
	if o.state != prepared {
		return
	}
	o.net.Send(o.name, deskNode, inquireMsg{})
	o.clock.After(o.name, resendMs, o.inquire)
}

func runTwoPhase(net Net, clock Clock, mark Marker, disks Disks, out *Outcome) {
	d := &desk{net: net, clock: clock, mark: mark, disk: disks.Desk}
	net.AddNode(deskNode, d)
	net.AddNode(roadsNode, &office{name: roadsNode, net: net, clock: clock, mark: mark, disk: disks.Roads, out: out})
	net.AddNode(parksNode, &office{name: parksNode, net: net, clock: clock, mark: mark, disk: disks.Parks, out: out})
	clock.After(deskNode, 1, d.start)
}
