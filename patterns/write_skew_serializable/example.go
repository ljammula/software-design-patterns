package main

import (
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
	Now() int64
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

const (
	registerNode = "register"
	capacity     = 100 // units of water the canal can give out a day
	maxRestarts  = 8   // aborts one farm accepts before it gives up
)

// Config chooses what the register checks at commit. Every commit is checked for a write that clashes
// with a newer committed write to the same row (snapshot isolation). With Track it also keeps what each
// transaction read, and aborts a commit that is the middle of a dangerous pair of read-write conflicts.
type Config struct{ Track bool }

// Farm is one client: its allotment at the start, the increase it asks for, when it starts and how long it
// takes between reading the allotments and committing.
type Farm struct {
	Name     string
	Allotted int64
	Want     int64
	StartAt  int64
	ThinkMs  int64
}

// Result is how one farm's request ended.
type Result struct {
	Granted   bool  // its commit raised its allotment
	Declined  bool  // it saw no room and committed without a write
	GaveUp    bool  // it was aborted too often
	ReadTotal int64 // the total allotment its last attempt read
	Aborts    int64
}

// Outcome is what the register and the farms ended with. It fills in as the simulation runs.
type Outcome struct {
	Results []Result // in the order of the farms
	Totals  []int64  // the total allotted after every commit that wrote, starting with the initial total
	Aborts  int64
	DoneAt  int64 // virtual ms of the last answer a farm got, 0 when none came
}

// beginReq opens a transaction and declares the rows it will read.
type beginReq struct{ Reads []int }

type beginResp struct {
	Txn    int64
	Values []int64 // every allotment in the transaction's snapshot
}

// commitReq asks to commit. A request without a write only ends a transaction that found no room.
type commitReq struct {
	Txn   int64
	Write bool
	Row   int
	Value int64
}

type commitResp struct{ OK bool }

type version struct{ stamp, value int64 }

// txn is the register's record of one transaction: which rows it read and which row it wrote.
type txn struct {
	id, start, end int64 // end is 0 until the transaction commits
	reads          []int
	wrote          int // the row it wrote, or -1
	aborted        bool
}

// register stores every row's versions and one record per transaction.
type register struct {
	net  Net
	mark Marker
	cfg  Config
	out  *Outcome
	rows [][]version
	txns []*txn
	tick int64 // one step per begin and per commit
}

func (r *register) Receive(from string, msg any) {
	switch m := msg.(type) {
	case beginReq:
		r.begin(from, m)
	case commitReq:
		r.commit(from, m)
	}
}

// begin starts a transaction and records the read set it declared. Only those rows count when the
// register looks for a dangerous pair; the snapshot it returns still holds every row.
func (r *register) begin(from string, m beginReq) {
	r.tick++
	t := &txn{id: int64(len(r.txns) + 1), start: r.tick, wrote: -1, reads: slices.Clone(m.Reads)}
	r.txns = append(r.txns, t)
	r.net.Send(registerNode, from, beginResp{Txn: t.id, Values: r.snapshot(t.start)})
}

// snapshot is every row's value as of a transaction's start: the newest version stamped before it.
func (r *register) snapshot(start int64) []int64 {
	out := make([]int64, len(r.rows))
	for i, vs := range r.rows {
		for _, v := range vs {
			if v.stamp < start {
				out[i] = v.value
			}
		}
	}
	return out
}

func (r *register) latest(row int) version { return r.rows[row][len(r.rows[row])-1] }

// commit decides a commit. The dangerous-pair check runs here, at the commit of the transaction that
// would be the middle of the pair, so a read-only transaction commits without any check: it can
// never be the middle (it writes nothing), and a later writer that it overlaps sees its declared
// reads and is the one that aborts.
func (r *register) commit(from string, m commitReq) {
	t := r.txns[m.Txn-1]
	if m.Write && r.mustAbort(t, m.Row) {
		t.aborted = true
		r.mark.Mark(registerNode, "abort")
		r.net.Send(registerNode, from, commitResp{OK: false})
		return
	}
	r.tick++
	t.end = r.tick
	if m.Write {
		t.wrote = m.Row
		r.rows[m.Row] = append(r.rows[m.Row], version{stamp: t.end, value: m.Value})
		r.out.Totals = append(r.out.Totals, r.total())
	}
	r.net.Send(registerNode, from, commitResp{OK: true})
}

func (r *register) total() int64 {
	sum := int64(0)
	for i := range r.rows {
		sum += r.latest(i).value
	}
	return sum
}

// mustAbort is true when the commit clashes with a newer write to its row, or, with Track, when it is the
// middle of two read-write conflicts: it read a row that a concurrent committed transaction wrote, and a
// concurrent transaction read the row it is about to write.
func (r *register) mustAbort(t *txn, row int) bool {
	if r.latest(row).stamp > t.start {
		return true
	}
	return r.cfg.Track && r.readOvertaken(t) && r.writeWasRead(t, row)
}

// concurrent is true for a transaction that overlapped t: it committed after t began, or it is still open.
func concurrent(t, other *txn) bool {
	return other != t && !other.aborted && (other.end == 0 || other.end > t.start)
}

// readOvertaken is true when a concurrent transaction committed a write to a row that t read, so t did
// not see it.
func (r *register) readOvertaken(t *txn) bool {
	return slices.ContainsFunc(r.txns, func(o *txn) bool {
		return concurrent(t, o) && o.end != 0 && o.wrote >= 0 && slices.Contains(t.reads, o.wrote)
	})
}

// writeWasRead is true when a concurrent transaction read the row t is about to write, and so did not
// see the write.
func (r *register) writeWasRead(t *txn, row int) bool {
	return slices.ContainsFunc(r.txns, func(o *txn) bool { return concurrent(t, o) && slices.Contains(o.reads, row) })
}

// farm makes one request: read every allotment, commit its own raise if the total still fits.
type farm struct {
	idx    int
	f      Farm
	reads  []int // the rows it declares reading: all of them
	net    Net
	clock  Clock
	mark   Marker
	out    *Outcome
	writes bool // the attempt in progress sent a write
}

func (p *farm) begin() {
	p.mark.Mark(p.f.Name, "read")
	p.net.Send(p.f.Name, registerNode, beginReq{Reads: p.reads})
}

func (p *farm) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case beginResp:
		p.decide(m)
	case commitResp:
		if m.OK {
			p.finish()
		} else {
			p.restart()
		}
	}
}

func (p *farm) decide(m beginResp) {
	total := int64(0)
	for _, v := range m.Values {
		total += v
	}
	p.out.Results[p.idx].ReadTotal = total
	p.writes = total+p.f.Want <= capacity
	req := commitReq{Txn: m.Txn, Write: p.writes, Row: p.idx, Value: m.Values[p.idx] + p.f.Want}
	p.clock.After(p.f.Name, p.f.ThinkMs, func() {
		p.mark.Mark(p.f.Name, "commit")
		p.net.Send(p.f.Name, registerNode, req)
	})
}

func (p *farm) finish() {
	p.mark.Mark(p.f.Name, "finished")
	res := &p.out.Results[p.idx]
	res.Granted, res.Declined = p.writes, !p.writes
	p.out.DoneAt = p.clock.Now()
}

func (p *farm) restart() {
	res := &p.out.Results[p.idx]
	res.Aborts++
	p.out.Aborts++
	if res.Aborts > maxRestarts {
		res.GaveUp = true
		return
	}
	p.begin()
}

// Run registers the register and the farms and schedules each farm's first read. The result fills in
// while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config, farms []Farm) *Outcome {
	out := &Outcome{Results: make([]Result, len(farms))}
	r := &register{net: net, mark: mark, cfg: cfg, out: out}
	total := int64(0)
	for _, f := range farms {
		r.rows = append(r.rows, []version{{stamp: 0, value: f.Allotted}})
		total += f.Allotted
	}
	out.Totals = []int64{total}
	net.AddNode(registerNode, r)
	allRows := make([]int, len(farms))
	for i := range allRows {
		allRows[i] = i
	}
	for i, f := range farms {
		p := &farm{idx: i, reads: allRows, f: f, net: net, clock: clock, mark: mark, out: out}
		net.AddNode(f.Name, p)
		clock.After(f.Name, f.StartAt, p.begin)
	}
	return out
}

// exampleFarms are the two farms of the example: Orchard and Paddock hold 45 and 35 units and each asks
// for 15 more, starting 2 ms apart. Each waits 10 ms between its read and its commit, so both read before
// either commit can arrive.
func exampleFarms() []Farm {
	return []Farm{
		{Name: "orchard", Allotted: 45, Want: 15, StartAt: 0, ThinkMs: 10},
		{Name: "paddock", Allotted: 35, Want: 15, StartAt: 2, ThinkMs: 10},
	}
}

const runUntilMs = 2000

// Scenario runs the example's farms against one register in a simulated world.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{})
	out := Run(w, w, w.Log, cfg, exampleFarms())
	w.Run(runUntilMs)
	return out, w
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Correct is the one invariant: the total allotted is within the canal's capacity after every commit.
func Correct(o Outcome) bool {
	for _, t := range o.Totals {
		if t > capacity {
			return false
		}
	}
	return true
}
