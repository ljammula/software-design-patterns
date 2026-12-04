package main

import "slices"

// desk is one copy of the job list. The leader takes jobs from the client; a follower stores what the
// leader sends, in order.
type desk struct {
	name    string
	net     Net
	cfg     Config
	epoch   int64 // the newest leadership the desk has heard of; copies from an older one are refused
	leader  bool
	log     []string
	later   map[int64]string // jobs that arrived ahead of an earlier one
	waiting map[int64]waiter // leader: jobs not yet acknowledged, by position in the log
}

// waiter is the client to tell and the client's own number for the job.
type waiter struct {
	to  string
	seq int64
}

func (d *desk) Receive(from string, msg any) {
	switch m := msg.(type) {
	case writeReq:
		d.onWrite(from, m)
	case replicate:
		d.onReplicate(from, m)
	case replicaAck:
		d.onReplicaAck(m)
	case logQuery:
		d.net.Send(d.name, from, logReport{Len: int64(len(d.log))})
	case announce:
		d.onAnnounce(m)
	case readLog:
		d.net.Send(d.name, from, logIs{Values: slices.Clone(d.log)})
	}
}

// onWrite stores the job and copies it to every other desk. The leader answers at once, or once a
// follower has the job, depending on the configuration.
func (d *desk) onWrite(from string, m writeReq) {
	if !d.leader {
		return
	}
	d.log = append(d.log, m.Value)
	seq := int64(len(d.log))
	if d.cfg.AckAfterFollower {
		d.waiting[seq] = waiter{to: from, seq: m.Seq}
	} else {
		d.net.Send(d.name, from, writeAck{Seq: m.Seq})
	}
	for _, to := range []string{mainDesk, eastDesk, westDesk} {
		if to != d.name {
			d.net.Send(d.name, to, replicate{Epoch: d.epoch, Seq: seq, Value: m.Value})
		}
	}
}

// onReplicate keeps the log a prefix: a job is stored only once every earlier one is. A copy from a
// leadership older than the desk's own is ignored.
func (d *desk) onReplicate(from string, m replicate) {
	if m.Epoch < d.epoch || d.leader {
		return
	}
	d.later[m.Seq] = m.Value
	for {
		next := int64(len(d.log)) + 1
		v, ok := d.later[next]
		if !ok {
			return
		}
		d.log = append(d.log, v)
		delete(d.later, next)
		if d.cfg.AckAfterFollower {
			d.net.Send(d.name, from, replicaAck{Epoch: m.Epoch, Seq: next})
		}
	}
}

// onReplicaAck is the first follower's confirmation of a job: now the leader tells the client.
func (d *desk) onReplicaAck(m replicaAck) {
	w, ok := d.waiting[m.Seq]
	if !ok || m.Epoch != d.epoch {
		return
	}
	delete(d.waiting, m.Seq)
	d.net.Send(d.name, w.to, writeAck{Seq: w.seq})
}

func (d *desk) onAnnounce(m announce) {
	if m.Epoch <= d.epoch {
		return
	}
	d.epoch = m.Epoch
	d.leader = m.Leader == d.name
	if d.leader {
		d.catchUp()
	}
}

// catchUp sends the new leader's whole log to the other follower, so that jobs written after the
// failover reach a follower that holds every job before them and can be acknowledged.
func (d *desk) catchUp() {
	for _, to := range followers {
		if to == d.name {
			continue
		}
		for i, v := range d.log {
			d.net.Send(d.name, to, replicate{Epoch: d.epoch, Seq: int64(i + 1), Value: v})
		}
	}
}
