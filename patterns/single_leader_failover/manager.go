package main

// report is one follower's answer to the manager's question: how many jobs does it hold.
type report struct {
	from string
	jobs int64
}

// manager watches the leader's heartbeats. When they stop it asks the followers what they hold,
// picks a new leader and tells everyone.
type manager struct {
	net      Net
	clock    Clock
	mark     Marker
	cfg      Config
	lastBeat int64
	failed   bool
	decided  bool
	reports  []report
}

func (m *manager) Receive(from string, msg any) {
	switch v := msg.(type) {
	case heartbeat:
		m.lastBeat = m.clock.Now()
	case logReport:
		m.onReport(from, v)
	}
}

// tick looks for silence; once it finds it, it stops looking.
func (m *manager) tick() {
	if m.clock.Now()-m.lastBeat <= silenceMs {
		m.clock.After(managerNode, tickMs, m.tick)
		return
	}
	m.failed = true
	m.mark.Mark(managerNode, "leader_lost")
	for _, f := range followers {
		m.net.Send(managerNode, f, logQuery{})
	}
}

func (m *manager) onReport(from string, v logReport) {
	if !m.failed || m.decided {
		return
	}
	m.reports = append(m.reports, report{from: from, jobs: v.Len})
	if m.cfg.PromoteLongest && len(m.reports) < len(followers) {
		return
	}
	m.decided = true
	m.promote(m.choose())
}

// choose is the first report when promotion is naive, else the longest, the lower name on a tie.
func (m *manager) choose() string {
	best := m.reports[0]
	if !m.cfg.PromoteLongest {
		return best.from
	}
	for _, r := range m.reports[1:] {
		if r.jobs > best.jobs || (r.jobs == best.jobs && r.from < best.from) {
			best = r
		}
	}
	return best.from
}

func (m *manager) promote(leader string) {
	m.mark.Mark(managerNode, "promoted")
	for _, to := range append(append([]string{}, followers...), clientNode) {
		m.net.Send(managerNode, to, announce{Epoch: 2, Leader: leader})
	}
}
