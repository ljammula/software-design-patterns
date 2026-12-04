package main

// version is the stock of one shop as committed at one commit number.
type version struct{ ts, stock int64 }

// pin is a count's claim on the versions it reads from.
type pin struct{ count, snap int64 }

// shops is the order the store visits them in.
var shops = []string{northShop, southShop}

// store is the database. A move changes both shops in one commit.
type store struct {
	net      Net
	mark     Marker
	cfg      Config
	out      *Outcome
	ts       int64 // the latest commit number
	versions map[string][]version
	pins     []pin
}

func newStore(net Net, mark Marker, cfg Config, out *Outcome) *store {
	s := &store{net: net, mark: mark, cfg: cfg, out: out, ts: 1, versions: map[string][]version{
		northShop: {{ts: 1, stock: startNorth}},
		southShop: {{ts: 1, stock: startSouth}},
	}}
	out.PeakVersions = s.held()
	return s
}

func (s *store) Receive(from string, msg any) {
	switch m := msg.(type) {
	case readReq:
		s.onRead(from, m)
	case countDone:
		s.unpin(m.Count)
	case moveReq:
		s.onMove(m)
	}
}

// onRead answers with the latest value, or with snapshots with the value as of the count's first read.
// The first read of a count fixes its snapshot at the latest commit and pins it.
func (s *store) onRead(from string, m readReq) {
	snap := int64(0)
	if s.cfg.Snapshots {
		snap = m.Snap
		if snap == 0 {
			snap = s.ts
			s.pins = append(s.pins, pin{count: m.Count, snap: snap})
		}
	}
	s.net.Send(dbNode, from, readResp{Count: m.Count, Shop: m.Shop, Stock: s.stockAt(m.Shop, snap), Snap: snap})
}

// stockAt is the newest version no later than snap, or the latest when snap is 0.
func (s *store) stockAt(shop string, snap int64) int64 {
	list := s.versions[shop]
	for i := len(list) - 1; i >= 0; i-- {
		if snap == 0 || list[i].ts <= snap {
			return list[i].stock
		}
	}
	return list[0].stock
}

// onMove commits a shift of stock as one commit that writes both shops.
func (s *store) onMove(m moveReq) {
	s.ts++
	s.write(m.From, s.stockAt(m.From, 0)-m.N)
	s.write(m.To, s.stockAt(m.To, 0)+m.N)
	s.out.Pairs = append(s.out.Pairs, Pair{North: s.stockAt(northShop, 0), South: s.stockAt(southShop, 0)})
	s.mark.Mark(dbNode, "move_committed")
	s.out.PeakVersions = max(s.out.PeakVersions, s.held())
	s.collect()
}

// write stores a new version, keeping the old ones only when snapshots are on.
func (s *store) write(shop string, stock int64) {
	v := version{ts: s.ts, stock: stock}
	if s.cfg.Snapshots {
		s.versions[shop] = append(s.versions[shop], v)
		return
	}
	s.versions[shop] = []version{v}
}

func (s *store) unpin(count int64) {
	for i, p := range s.pins {
		if p.count == count {
			s.pins = append(s.pins[:i], s.pins[i+1:]...)
			break
		}
	}
	s.collect()
}

// collect clears every version that no pinned count and no later read can reach: those older than the
// newest version at or before the oldest pinned snapshot.
func (s *store) collect() {
	horizon := s.ts
	for _, p := range s.pins {
		horizon = min(horizon, p.snap)
	}
	for _, shop := range shops {
		list := s.versions[shop]
		keep := 0
		for i, v := range list {
			if v.ts <= horizon {
				keep = i
			}
		}
		s.out.Collected += int64(keep)
		s.versions[shop] = list[keep:]
	}
}

func (s *store) held() int64 {
	n := 0
	for _, shop := range shops {
		n += len(s.versions[shop])
	}
	return int64(n)
}
