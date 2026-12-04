package main

import "slices"

// client sends jobs to the leader it knows of and, at the end, asks that leader for its list.
type client struct {
	net    Net
	clock  Clock
	mark   Marker
	out    *Outcome
	sentAt map[int64]int64
}

func (c *client) write(seq int64) {
	if seq == 1 {
		c.mark.Mark(clientNode, "write")
	}
	c.sentAt[seq] = c.clock.Now()
	c.net.Send(clientNode, c.out.Leader, writeReq{Seq: seq, Value: jobName(seq)})
}

func (c *client) ask() { c.net.Send(clientNode, c.out.Leader, readLog{}) }

func (c *client) Receive(from string, msg any) {
	switch m := msg.(type) {
	case writeAck:
		c.out.Acked = append(c.out.Acked, m.Seq)
		c.out.AckWaitMs += c.clock.Now() - c.sentAt[m.Seq]
	case announce:
		c.out.Leader = m.Leader
	case logIs:
		c.verify(m.Values)
	}
}

// verify lists the acknowledged jobs that the leader in force does not hold.
func (c *client) verify(held []string) {
	c.out.Checked = true
	c.out.Lost = []int64{}
	for _, seq := range c.out.Acked {
		if !slices.Contains(held, jobName(seq)) {
			c.out.Lost = append(c.out.Lost, seq)
		}
	}
	c.mark.Mark(clientNode, "verified")
}
