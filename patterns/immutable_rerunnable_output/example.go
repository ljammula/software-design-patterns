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

// Config is one run. The trail guide has Sheets sheets and is on edition 1; a nightly job builds edition 2.
// With Publish set the job writes the new sheets to a new folder and moves a pointer to it when all are there;
// otherwise it overwrites the sheets in place. ReadAt are the times, in ms, at which the reader fetches the guide.
type Config struct {
	Publish bool
	Sheets  int
	ReadAt  []int64
}

// Read is one fetch of the whole guide: the edition of each sheet, in sheet order.
type Read struct {
	At       int64
	Editions []int64
}

// Whole is true when every sheet is from one edition.
func (r Read) Whole() bool {
	return len(r.Editions) > 0 && !slices.ContainsFunc(r.Editions, func(e int64) bool { return e != r.Editions[0] })
}

// Outcome is what the run came to. It fills in as the simulation runs.
type Outcome struct {
	Reads       []Read
	Published   bool
	PublishedAt int64 // when the job first finished: the last sheet in place, or the pointer moved
	Files       int   // sheet files the store holds at the end
}

const (
	jobNode    = "job"
	storeNode  = "store"
	readerNode = "reader"
	stepMs     = 15 // time the job spends preparing each sheet
	oldEdition = 1
	newEdition = 2
	oldDir     = "edition-1"
	newDir     = "edition-2"
)

type writeReq struct {
	Seq     int64
	Path    string
	Edition int64
}

type pointerReq struct {
	Seq int64
	Dir string
}

type writeAck struct {
	Seq     int64
	Pointer bool
}

type readReq struct {
	Read  int
	Sheet int
	Path  string
}

type readResp struct {
	Read    int
	Sheet   int
	Edition int64
}

type dirReq struct{ Read int }

type dirResp struct {
	Read int
	Dir  string
}

// sheetPath is the path of sheet i (from 0) in a folder. Without publishing there is one folder, the root.
func sheetPath(dir string, i int) string {
	if dir == "" {
		return "sheet-" + strconv.Itoa(i+1)
	}
	return dir + "/sheet-" + strconv.Itoa(i+1)
}

// store holds the sheets and, when publishing, the pointer to the folder readers use. Writes are applied one at
// a time, so a pointer move is a single step.
type store struct {
	net     Net
	out     *Outcome
	paths   []string
	edition map[string]int64
	pointer string
}

func (s *store) put(path string, edition int64) {
	if !slices.Contains(s.paths, path) {
		s.paths = append(s.paths, path)
	}
	s.edition[path] = edition
	s.out.Files = len(s.paths)
}

func (s *store) Receive(from string, msg any) {
	switch m := msg.(type) {
	case writeReq:
		s.put(m.Path, m.Edition)
		s.net.Send(storeNode, from, writeAck{Seq: m.Seq})
	case pointerReq:
		s.pointer = m.Dir
		s.net.Send(storeNode, from, writeAck{Seq: m.Seq, Pointer: true})
	case dirReq:
		s.net.Send(storeNode, from, dirResp{Read: m.Read, Dir: s.pointer})
	case readReq:
		s.net.Send(storeNode, from, readResp{Read: m.Read, Sheet: m.Sheet, Edition: s.edition[m.Path]})
	}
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

// job builds edition 2 one sheet at a time, waiting for the store to confirm each write. A crash loses its place:
// when it is restarted it begins again from the first sheet.
type job struct {
	net    Net
	clock  Clock
	mark   Marker
	cfg    Config
	out    *Outcome
	stages *stageMarks
	next   int   // the sheet being written, from 0
	seq    int64 // the attempt's current write
}

// Restart runs when the crashed job is brought back: nothing of the earlier attempt is remembered.
func (j *job) Restart() { j.begin() }

func (j *job) begin() {
	j.next = 0
	j.seq++
	j.clock.After(jobNode, stepMs, j.step)
}

// step sends the next sheet, or the pointer move once every sheet is in place.
func (j *job) step() {
	if j.stages.first("write") {
		j.mark.Mark(jobNode, "write")
	}
	if j.next < j.cfg.Sheets {
		dir := ""
		if j.cfg.Publish {
			dir = newDir
		}
		j.net.Send(jobNode, storeNode, writeReq{Seq: j.seq, Path: sheetPath(dir, j.next), Edition: newEdition})
		return
	}
	j.net.Send(jobNode, storeNode, pointerReq{Seq: j.seq, Dir: newDir})
}

func (j *job) Receive(_ string, msg any) {
	ack, ok := msg.(writeAck)
	if !ok || ack.Seq != j.seq {
		return
	}
	if ack.Pointer {
		j.publish()
		return
	}
	j.next++
	switch {
	case j.next < j.cfg.Sheets:
		j.clock.After(jobNode, stepMs, j.step)
	case j.cfg.Publish:
		j.step()
	default:
		j.publish()
	}
}

// publish notes that the new edition is complete for readers.
func (j *job) publish() {
	if !j.out.Published {
		j.out.Published, j.out.PublishedAt = true, j.clock.Now()
	}
	if j.stages.first("published") {
		j.mark.Mark(jobNode, "published")
	}
}

// reader fetches every sheet of the guide, once per scheduled read.
type reader struct {
	net     Net
	clock   Clock
	mark    Marker
	cfg     Config
	out     *Outcome
	stages  *stageMarks
	started []int64 // start time of each read
	got     [][]int64
	left    []int
}

func (r *reader) start() {
	if r.stages.first("read") {
		r.mark.Mark(readerNode, "read")
	}
	id := len(r.started)
	r.started = append(r.started, r.clock.Now())
	r.got = append(r.got, make([]int64, r.cfg.Sheets))
	r.left = append(r.left, r.cfg.Sheets)
	if r.cfg.Publish {
		r.net.Send(readerNode, storeNode, dirReq{Read: id})
		return
	}
	r.fetch(id, "")
}

func (r *reader) fetch(id int, dir string) {
	for i := 0; i < r.cfg.Sheets; i++ {
		r.net.Send(readerNode, storeNode, readReq{Read: id, Sheet: i, Path: sheetPath(dir, i)})
	}
}

func (r *reader) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case dirResp:
		r.fetch(m.Read, m.Dir)
	case readResp:
		r.got[m.Read][m.Sheet] = m.Edition
		r.left[m.Read]--
		if r.left[m.Read] == 0 {
			r.out.Reads = append(r.out.Reads, Read{At: r.started[m.Read], Editions: r.got[m.Read]})
		}
	}
}

// Run registers the store, the job and the reader, starts the job at time 0 and schedules each read.
// The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	stages := &stageMarks{}
	s := &store{net: net, out: out, edition: map[string]int64{}}
	dir := ""
	if cfg.Publish {
		s.pointer, dir = oldDir, oldDir
	}
	for i := 0; i < cfg.Sheets; i++ {
		s.put(sheetPath(dir, i), oldEdition)
	}
	net.AddNode(storeNode, s)
	j := &job{net: net, clock: clock, mark: mark, cfg: cfg, out: out, stages: stages}
	net.AddNode(jobNode, j)
	r := &reader{net: net, clock: clock, mark: mark, cfg: cfg, out: out, stages: stages}
	net.AddNode(readerNode, r)
	j.begin()
	for _, at := range cfg.ReadAt {
		clock.After(readerNode, at, r.start)
	}
	return out
}

const runUntilMs = 3000

// Scenario runs one config in a simulated world with the given faults.
func Scenario(seed uint64, cfg Config, faults []sim.Fault, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults, MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}
