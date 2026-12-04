package main

// auditor counts the stock by reading the north shop and then the south shop.
type auditor struct {
	net   Net
	mark  Marker
	cfg   Config
	out   *Outcome
	north []int64 // the north reading of each count, kept until the south one arrives
}

func (a *auditor) start(count int64) {
	if count == 1 {
		a.mark.Mark(auditorNode, "first_read")
	}
	a.net.Send(auditorNode, dbNode, readReq{Count: count, Shop: northShop})
}

func (a *auditor) Receive(from string, msg any) {
	m, ok := msg.(readResp)
	if !ok {
		return
	}
	if m.Shop == northShop {
		a.north[m.Count-1] = m.Stock
		if m.Count == 1 {
			a.mark.Mark(auditorNode, "second_read")
		}
		a.net.Send(auditorNode, dbNode, readReq{Count: m.Count, Shop: southShop, Snap: m.Snap})
		return
	}
	a.out.Counts[m.Count-1] = Count{North: a.north[m.Count-1], South: m.Stock, Done: true}
	if m.Count == 1 {
		a.mark.Mark(auditorNode, "counted")
	}
	if a.cfg.Snapshots {
		a.net.Send(auditorNode, dbNode, countDone{Count: m.Count})
	}
}
