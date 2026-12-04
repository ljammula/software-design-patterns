package main

import (
	"strconv"

	"github.com/ljammula/software-design-patterns/sim"
)

// Net is the network the example needs.
type Net interface {
	Send(from, to string, msg any)
	AddNode(name string, h sim.Handler)
}

// Clock is the timer source the example needs.
type Clock interface {
	Now() int64
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Config is one run. Check makes a hut refuse a request for a row it does not hold and answer with the
// newest map it knows. The row of pitches 4 to 6 moves from hut-2 to hut-3 at MoveAt when Move is set.
// The app reads pitch 5 Reads times, ReadEvery ms apart from ReadFirst, and refreshes its cached map every
// RefreshEvery ms. The warden books pitch 5 at WriteAt, after asking placement who holds it.
type Config struct {
	Check        bool
	Move         bool
	MoveAt       int64
	Reads        int
	ReadFirst    int64
	ReadEvery    int64
	RefreshEvery int64
	WriteAt      int64
}

// Fixed shape of the campsite: 9 pitches in 3 rows, one hut per row at first.
const (
	rows       = 3
	pitchesRow = 3
	movedRow   = 1 // pitches 4 to 6
	watchedKey = 5
	retryMs    = 10
	maxTries   = 8
	placement  = "placement"
	app        = "app"
	warden     = "warden"
	bookedText = "booked"
	freeText   = "free"
)

func rowOf(pitch int) int { return (pitch - 1) / pitchesRow }

func hutName(row int) string { return "hut-" + strconv.Itoa(row+1) }

// shardMap says which hut holds each row, and how new that knowledge is.
type shardMap struct {
	Version int64
	Owner   [rows]string
}

func initialMap() shardMap {
	m := shardMap{Version: 1}
	for r := range m.Owner {
		m.Owner[r] = hutName(r)
	}
	return m
}

func (m shardMap) moved(row int, to string) shardMap {
	m.Version++
	m.Owner[row] = to
	return m
}

// record is one pitch's booking and its version.
type record struct {
	Value   string
	Version int64
}

type readReq struct {
	ID  int64
	Key int
}

type writeReq struct {
	ID    int64
	Key   int
	Value string
}

type answer struct {
	ID   int64
	Key  int
	From string
	Rec  record
}

type redirect struct {
	ID  int64
	Map shardMap
}

type mapReq struct{}

type mapReply struct{ Map shardMap }

type release struct {
	Row int
	Map shardMap
}

type handoff struct {
	Row  int
	Recs [pitchesRow]record
	Map  shardMap
}

type moved struct{ Map shardMap }

// Event kinds in the ownership ledger.
const (
	evGain   = "gain"
	evLose   = "lose"
	evAnswer = "answer"
)

// Event is one line of the ledger the invariant is checked against.
type Event struct {
	At   int64
	Kind string
	Node string
	Row  int
}

// ReadRecord is one answered read.
type ReadRecord struct {
	SentAt, DoneAt int64
	Node           string
	Rec            record
}

// Outcome is what the run did. It fills in as the simulation runs.
type Outcome struct {
	Events       []Event
	Reads        []ReadRecord
	Attempted    int // reads started
	Redirects    int
	WriteAcked   bool
	WriteAckedAt int64
	oldAsked     bool // a hut has been asked for a row it no longer holds
	resolved     bool // the read_resolved mark is out
}

// add appends one line to the ledger.
func (o *Outcome) add(at int64, kind, node string, row int) {
	o.Events = append(o.Events, Event{At: at, Kind: kind, Node: node, Row: row})
}

// hut serves the pitches of the rows it holds.
type hut struct {
	name  string
	net   Net
	clock Clock
	mark  Marker
	out   *Outcome
	check bool
	owns  [rows]bool
	known shardMap
	data  map[int]record
}

func (h *hut) holds(key int) bool { return h.owns[rowOf(key)] }

func (h *hut) Receive(from string, msg any) {
	switch m := msg.(type) {
	case readReq:
		h.onRead(from, m)
	case writeReq:
		h.onWrite(from, m)
	case release:
		h.onRelease(m)
	case handoff:
		h.onHandoff(m)
	}
}

// refuse is true when the hut must turn a request away; it notes the first request for a row it gave up.
func (h *hut) refuse(from string, id int64, key int) bool {
	row := rowOf(key)
	if h.owns[row] {
		return false
	}
	if h.known.Version > 1 && h.known.Owner[row] != h.name && !h.out.oldAsked {
		h.out.oldAsked = true
		h.mark.Mark(h.name, "old_owner_asked")
	}
	_, have := h.data[key]
	if h.check || !have {
		h.net.Send(h.name, from, redirect{ID: id, Map: h.known})
		return true
	}
	return false
}

func (h *hut) onRead(from string, m readReq) {
	if h.refuse(from, m.ID, m.Key) {
		return
	}
	h.out.add(h.clock.Now(), evAnswer, h.name, rowOf(m.Key))
	h.net.Send(h.name, from, answer{ID: m.ID, Key: m.Key, From: h.name, Rec: h.data[m.Key]})
}

func (h *hut) onWrite(from string, m writeReq) {
	if h.refuse(from, m.ID, m.Key) {
		return
	}
	old := h.data[m.Key]
	h.data[m.Key] = record{Value: m.Value, Version: old.Version + 1}
	h.net.Send(h.name, from, answer{ID: m.ID, Key: m.Key, From: h.name, Rec: h.data[m.Key]})
}

// onRelease gives the row up: the hut stops holding it, learns the new map and sends the row's records on.
// The records stay in its own store, as a hut that has not yet cleaned up would keep them.
func (h *hut) onRelease(m release) {
	h.owns[m.Row] = false
	h.known = m.Map
	h.out.add(h.clock.Now(), evLose, h.name, m.Row)
	var recs [pitchesRow]record
	for i := range recs {
		recs[i] = h.data[m.Row*pitchesRow+i+1]
	}
	h.net.Send(h.name, m.Map.Owner[m.Row], handoff{Row: m.Row, Recs: recs, Map: m.Map})
}

func (h *hut) onHandoff(m handoff) {
	for i, r := range m.Recs {
		h.data[m.Row*pitchesRow+i+1] = r
	}
	h.owns[m.Row] = true
	h.known = m.Map
	h.out.add(h.clock.Now(), evGain, h.name, m.Row)
	h.net.Send(h.name, placement, moved{Map: m.Map})
}

// placementNode holds the authoritative map and runs the move.
type placementNode struct {
	net  Net
	mark Marker
	cur  shardMap
}

func (p *placementNode) Receive(from string, msg any) {
	switch m := msg.(type) {
	case mapReq:
		p.net.Send(placement, from, mapReply{Map: p.cur})
	case moved:
		p.cur = m.Map
		p.mark.Mark(placement, "moved")
	}
}

func (p *placementNode) move() {
	next := p.cur.moved(movedRow, hutName(movedRow+1))
	p.mark.Mark(placement, "move")
	p.net.Send(placement, p.cur.Owner[movedRow], release{Row: movedRow, Map: next})
}

// op is one request a client is working on.
type op struct {
	id     int64
	key    int
	write  bool
	value  string
	sentAt int64
	tries  int
	done   bool
}

// client sends requests to the hut its cached map names and follows redirects.
type client struct {
	name   string
	net    Net
	clock  Clock
	mark   Marker
	out    *Outcome
	cache  shardMap
	nextID int64
	ops    []*op
	onMap  func() // runs once on the next map reply
}

func (c *client) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case mapReply:
		c.learn(m.Map)
		if f := c.onMap; f != nil {
			c.onMap = nil
			f()
		}
	case redirect:
		c.onRedirect(m)
	case answer:
		c.onAnswer(m)
	}
}

func (c *client) learn(m shardMap) {
	if m.Version > c.cache.Version {
		c.cache = m
	}
}

func (c *client) find(id int64) *op {
	for _, o := range c.ops {
		if o.id == id {
			return o
		}
	}
	return nil
}

func (c *client) start(key int, write bool, value string) {
	c.nextID++
	o := &op{id: c.nextID, key: key, write: write, value: value, sentAt: c.clock.Now()}
	c.ops = append(c.ops, o)
	if !write {
		c.out.Attempted++
	}
	c.send(o)
}

func (c *client) send(o *op) {
	o.tries++
	to := c.cache.Owner[rowOf(o.key)]
	if o.write {
		c.net.Send(c.name, to, writeReq{ID: o.id, Key: o.key, Value: o.value})
		return
	}
	c.net.Send(c.name, to, readReq{ID: o.id, Key: o.key})
}

func (c *client) onRedirect(m redirect) {
	o := c.find(m.ID)
	if o == nil || o.done {
		return
	}
	c.out.Redirects++
	c.learn(m.Map)
	if o.tries < maxTries {
		c.clock.After(c.name, retryMs, func() { c.send(o) })
	}
}

func (c *client) onAnswer(m answer) {
	o := c.find(m.ID)
	if o == nil || o.done {
		return
	}
	o.done = true
	if o.write {
		c.out.WriteAcked, c.out.WriteAckedAt = true, c.clock.Now()
		return
	}
	c.out.Reads = append(c.out.Reads, ReadRecord{SentAt: o.sentAt, DoneAt: c.clock.Now(), Node: m.From, Rec: m.Rec})
	if c.out.oldAsked && !c.out.resolved {
		c.out.resolved = true
		c.mark.Mark(c.name, "read_resolved")
	}
}

// refreshLoop asks placement for the map every every ms until the last read has been sent.
func (c *client) refreshLoop(every, until int64) {
	c.clock.After(c.name, every, func() {
		c.net.Send(c.name, placement, mapReq{})
		if c.clock.Now() < until {
			c.refreshLoop(every, until)
		}
	})
}

// Run registers the nodes and schedules the move, the reads and the booking. The result fills in while
// the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	start := initialMap()
	for r := 0; r < rows; r++ {
		h := &hut{name: hutName(r), net: net, clock: clock, mark: mark, out: out, check: cfg.Check, known: start, data: map[int]record{}}
		h.owns[r] = true
		for k := r*pitchesRow + 1; k <= (r+1)*pitchesRow; k++ {
			h.data[k] = record{Value: freeText, Version: 1}
		}
		net.AddNode(h.name, h)
		out.add(0, evGain, h.name, r)
	}
	p := &placementNode{net: net, mark: mark, cur: start}
	net.AddNode(placement, p)
	reader := &client{name: app, net: net, clock: clock, mark: mark, out: out, cache: start}
	net.AddNode(app, reader)
	booker := &client{name: warden, net: net, clock: clock, mark: mark, out: out, cache: start}
	net.AddNode(warden, booker)
	if cfg.Move {
		clock.After(placement, cfg.MoveAt, p.move)
	}
	for i := 0; i < cfg.Reads; i++ {
		clock.After(app, cfg.ReadFirst+int64(i)*cfg.ReadEvery, func() { reader.start(watchedKey, false, "") })
	}
	last := cfg.ReadFirst + int64(cfg.Reads)*cfg.ReadEvery
	reader.refreshLoop(cfg.RefreshEvery, last)
	clock.After(warden, cfg.WriteAt, func() {
		booker.onMap = func() { booker.start(watchedKey, true, bookedText) }
		net.Send(warden, placement, mapReq{})
	})
	return out
}
