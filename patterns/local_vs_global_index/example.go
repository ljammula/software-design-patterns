package main

import (
	"crypto/sha256"
	"encoding/binary"
	"slices"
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
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Doc is one seed packet: a packet number and its species. Packets are stored on the shard their number hashes to.
type Doc struct {
	ID      int64
	Species string
}

// Op is one step of the workload: store a new packet, or look up every packet of a species.
type Op struct {
	Write bool
	Doc   Doc    // the packet to store, for a write
	Query string // the species to look up, for a read
}

// Config is one run. With Global false every shard indexes only the packets it stores (a local index); with
// Global true the index is split by species, so each species has one home shard that lists all its packets.
type Config struct {
	Global  bool
	Shards  int
	Preload []Doc
	Ops     []Op
}

// Answer is one finished lookup: what came back and what the client knew it had stored.
type Answer struct {
	Species string
	Got     []int64 // packet numbers, sorted
	Want    []int64 // packet numbers, sorted
	Asked   int     // shards the lookup was sent to
}

// Outcome is what the run came to. It fills in as the simulation runs.
type Outcome struct {
	Answers       []Answer
	OpsDone       int
	QueryMessages int64 // lookup requests and replies
	WriteMessages int64 // store requests, index updates and their acknowledgements
}

const (
	clientNode = "client"
	gapMs      = 5 // pause between one operation finishing and the next starting
)

type queryReq struct {
	Op   int
	Term string
}

type queryResp struct {
	Op  int
	IDs []int64
}

type putReq struct {
	Op  int
	Doc Doc
}

type putAck struct{ Op int }

type indexAdd struct {
	Op   int
	Term string
	ID   int64
}

type indexAck struct{ Op int }

// shardName is the name of shard i (counting from 1).
func shardName(i int) string { return "shard-" + strconv.Itoa(i) }

// ownerOf is the shard, from 0, that a key belongs to: the key's hash modulo the shard count.
func ownerOf(key string, shards int) int {
	sum := sha256.Sum256([]byte(key))
	return int(binary.BigEndian.Uint64(sum[:8]) % uint64(shards))
}

func packetKey(id int64) string { return "packet-" + strconv.FormatInt(id, 10) }

// shard stores packets and holds index entries: term -> packet numbers. A shard with a local index lists
// only its own packets; with a global index it lists every packet of the species it is home to.
type shard struct {
	index   int
	shards  int
	global  bool
	net     Net
	docs    []Doc
	posting map[string][]int64
	waiting map[int]string // global writes waiting for the index shard: operation -> client
}

func (s *shard) name() string { return shardName(s.index + 1) }

func (s *shard) addPosting(term string, id int64) {
	s.posting[term] = append(s.posting[term], id)
}

// load puts a packet on this shard before the run starts, with no messages.
func (s *shard) load(d Doc) {
	s.docs = append(s.docs, d)
	if !s.global {
		s.addPosting(d.Species, d.ID)
	}
}

// loadIndex adds an index entry on this shard before the run starts, with no messages.
func (s *shard) loadIndex(term string, id int64) { s.addPosting(term, id) }

func (s *shard) Receive(from string, msg any) {
	switch m := msg.(type) {
	case queryReq:
		ids := slices.Clone(s.posting[m.Term])
		s.net.Send(s.name(), from, queryResp{Op: m.Op, IDs: ids})
	case putReq:
		s.put(from, m)
	case indexAdd:
		s.addPosting(m.Term, m.ID)
		s.net.Send(s.name(), from, indexAck{Op: m.Op})
	case indexAck:
		client := s.waiting[m.Op]
		delete(s.waiting, m.Op)
		s.net.Send(s.name(), client, putAck{Op: m.Op})
	}
}

// put stores a packet. A local index is updated in the same step. A global index entry lives on the species'
// home shard: this shard asks it, and answers the client once the entry is in.
func (s *shard) put(from string, m putReq) {
	s.docs = append(s.docs, m.Doc)
	if !s.global {
		s.addPosting(m.Doc.Species, m.Doc.ID)
		s.net.Send(s.name(), from, putAck{Op: m.Op})
		return
	}
	home := ownerOf(m.Doc.Species, s.shards)
	if home == s.index {
		s.addPosting(m.Doc.Species, m.Doc.ID)
		s.net.Send(s.name(), from, putAck{Op: m.Op})
		return
	}
	s.waiting[m.Op] = from
	s.net.Send(s.name(), shardName(home+1), indexAdd{Op: m.Op, Term: m.Doc.Species, ID: m.Doc.ID})
}

// stageMarks makes each stage tag appear once, at its first occurrence.
type stageMarks struct{ seen []string }

func (s *stageMarks) first(tag string) bool {
	if slices.Contains(s.seen, tag) {
		return false
	}
	s.seen = append(s.seen, tag)
	return true
}

// client runs the operations one after another and checks each lookup against the packets it has stored.
type client struct {
	net     Net
	clock   Clock
	mark    Marker
	cfg     Config
	out     *Outcome
	stages  *stageMarks
	known   []Doc
	next    int
	opIndex int // the operation in progress
	expect  int // replies the lookup is still waiting for
	got     []int64
	asked   int
}

func (c *client) step() {
	if c.next == len(c.cfg.Ops) {
		return
	}
	c.opIndex = c.next
	c.next++
	op := c.cfg.Ops[c.opIndex]
	if op.Write {
		c.write(op.Doc)
	} else {
		c.query(op.Query)
	}
}

func (c *client) finishOp() {
	c.out.OpsDone++
	c.clock.After(clientNode, gapMs, c.step)
}

func (c *client) write(d Doc) {
	if c.stages.first("write") {
		c.mark.Mark(clientNode, "write")
	}
	c.known = append(c.known, d)
	c.net.Send(clientNode, shardName(ownerOf(packetKey(d.ID), c.cfg.Shards)+1), putReq{Op: c.opIndex, Doc: d})
}

func (c *client) query(species string) {
	if c.stages.first("query") {
		c.mark.Mark(clientNode, "query")
	}
	targets := c.cfg.Shards
	if c.cfg.Global {
		targets = 1
	}
	c.expect, c.asked, c.got = targets, targets, nil
	for i := 0; i < targets; i++ {
		to := i
		if c.cfg.Global {
			to = ownerOf(species, c.cfg.Shards)
		}
		c.net.Send(clientNode, shardName(to+1), queryReq{Op: c.opIndex, Term: species})
	}
}

func (c *client) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case putAck:
		if m.Op == c.opIndex {
			if c.stages.first("stored") {
				c.mark.Mark(clientNode, "stored")
			}
			c.finishOp()
		}
	case queryResp:
		if m.Op == c.opIndex {
			c.onResp(m)
		}
	}
}

func (c *client) onResp(m queryResp) {
	c.got = append(c.got, m.IDs...)
	c.expect--
	if c.expect > 0 {
		return
	}
	species := c.cfg.Ops[c.opIndex].Query
	if c.stages.first("answered") {
		c.mark.Mark(clientNode, "answered")
	}
	got := slices.Clone(c.got)
	slices.Sort(got)
	c.out.Answers = append(c.out.Answers, Answer{Species: species, Got: got, Want: c.idsOf(species), Asked: c.asked})
	c.finishOp()
}

// idsOf is the sorted numbers of the packets of a species that the client has stored so far.
func (c *client) idsOf(species string) []int64 {
	var ids []int64
	for _, d := range c.known {
		if d.Species == species {
			ids = append(ids, d.ID)
		}
	}
	slices.Sort(ids)
	return ids
}

// countingNet counts the messages of lookups and of stores, whoever sends them.
type countingNet struct {
	Net
	out *Outcome
}

func (n countingNet) Send(from, to string, msg any) {
	switch msg.(type) {
	case queryReq, queryResp:
		n.out.QueryMessages++
	case putReq, putAck, indexAdd, indexAck:
		n.out.WriteMessages++
	}
	n.Net.Send(from, to, msg)
}

// Run registers the shards and the client, loads the packets that already exist, and schedules the first
// operation at time 0. The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	counted := countingNet{Net: net, out: out}
	shards := make([]*shard, cfg.Shards)
	for i := range shards {
		shards[i] = &shard{index: i, shards: cfg.Shards, global: cfg.Global, net: counted,
			posting: map[string][]int64{}, waiting: map[int]string{}}
		net.AddNode(shardName(i+1), shards[i])
	}
	c := &client{net: counted, clock: clock, mark: mark, cfg: cfg, out: out, stages: &stageMarks{}}
	for _, d := range cfg.Preload {
		shards[ownerOf(packetKey(d.ID), cfg.Shards)].load(d)
		if cfg.Global {
			shards[ownerOf(d.Species, cfg.Shards)].loadIndex(d.Species, d.ID)
		}
		c.known = append(c.known, d)
	}
	net.AddNode(clientNode, c)
	clock.After(clientNode, 0, c.step)
	return out
}

// Scenario runs one config in a simulated world. The network keeps messages of one operation in order, and the
// client starts the next only after the last reply, so lookups see every earlier store.
func Scenario(seed uint64, cfg Config, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}

const runUntilMs = 100000
