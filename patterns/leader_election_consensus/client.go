package main

// client wants one value stored. It sends the value to every node, because it does not know which is
// leader, and asks again until some leader says it is committed.
type client struct {
	env
	name  string
	value string
	out   *Outcome
	done  bool
	tries int
}

func (c *client) send() {
	if c.done || c.tries >= maxTries {
		return
	}
	c.tries++
	for _, to := range nodeNames {
		c.net.Send(c.name, to, request{Value: c.value})
	}
	c.clock.After(c.name, retryMs, c.send)
}

func (c *client) Receive(_ string, msg any) {
	m, ok := msg.(committed)
	if !ok || c.done || m.Value != c.value {
		return
	}
	c.done = true
	c.out.Acks = append(c.out.Acks, Ack{Client: c.name, Value: c.value, Slot: m.Slot})
}
