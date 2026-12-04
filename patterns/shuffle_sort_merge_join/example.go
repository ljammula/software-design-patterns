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

// Marker records stage boundaries and per-worker results for diagrams.
type Marker interface {
	Mark(node, tag string)
	Result(node, name, data string)
}

// Rec is one record of an input: a join key and a payload.
type Rec struct{ Key, Val int64 }

// Pair is one joined row: the key, the left payload and the right payload.
type Pair struct{ Key, Left, Right int64 }

// Config is one join: N records per side. With Merge set, the records are split by key over Workers
// workers and each sorts and merges its share; otherwise one worker compares every pair.
type Config struct {
	Seed    uint64
	N       int
	Workers int
	Merge   bool
}

// Outcome is what the workers did. It fills in as the simulation runs.
type Outcome struct {
	Comparisons int64   // key comparisons, all workers
	PeakRecords []int64 // per worker: most records held in memory at once
	Pairs       []Pair  // joined rows, in the order workers produced them
	Finished    int     // workers that completed their share
}

const (
	inputNode = "input"
	workHint  = "worker-"
)

type recordMsg struct {
	Left bool
	Rec  Rec
}

type doneMsg struct{}

// workerName is the name of worker i (counting from 1).
func workerName(i int) string { return workHint + strconv.Itoa(i) }

// ownerOf is the worker, from 0, that a key belongs to: the key's hash modulo the worker count.
func ownerOf(key int64, workers int) int {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(key))
	sum := sha256.Sum256(buf[:])
	return int(binary.BigEndian.Uint64(sum[:8]) % uint64(workers))
}

// counter counts key comparisons for one worker.
type counter struct{ n *int64 }

func (c counter) compare(a, b Rec) int {
	*c.n++
	switch {
	case a.Key < b.Key:
		return -1
	case a.Key > b.Key:
		return 1
	}
	return 0
}

// sortedMergeJoin sorts both lists by key and merges them. A run of equal keys on both sides yields every
// left-right pair. It returns the rows and counts every key comparison it makes.
func sortedMergeJoin(left, right []Rec, c counter) []Pair {
	slices.SortFunc(left, c.compare)
	slices.SortFunc(right, c.compare)
	var rows []Pair
	i, j := 0, 0
	for i < len(left) && j < len(right) {
		switch d := c.compare(left[i], right[j]); {
		case d < 0:
			i++
		case d > 0:
			j++
		default:
			iEnd, jEnd := groupEnd(left, i, c), groupEnd(right, j, c)
			for a := i; a < iEnd; a++ {
				for b := j; b < jEnd; b++ {
					rows = append(rows, Pair{Key: left[a].Key, Left: left[a].Val, Right: right[b].Val})
				}
			}
			i, j = iEnd, jEnd
		}
	}
	return rows
}

// groupEnd is the index after the run of records equal in key to list[from].
func groupEnd(list []Rec, from int, c counter) int {
	end := from + 1
	for end < len(list) && c.compare(list[from], list[end]) == 0 {
		end++
	}
	return end
}

// mergeWorker holds its share of both inputs, then sorts and merges when the input has finished sending.
type mergeWorker struct {
	index       int
	workers     int
	out         *Outcome
	mark        Marker
	stages      *stageMarks
	left, right []Rec
}

func (m *mergeWorker) Receive(_ string, msg any) {
	switch r := msg.(type) {
	case recordMsg:
		if r.Left {
			m.left = append(m.left, r.Rec)
		} else {
			m.right = append(m.right, r.Rec)
		}
		m.out.PeakRecords[m.index] = max(m.out.PeakRecords[m.index], int64(len(m.left)+len(m.right)))
	case doneMsg:
		name := workerName(m.index + 1)
		if m.stages.first("sort") {
			m.mark.Mark(name, "sort")
		}
		rows := sortedMergeJoin(m.left, m.right, counter{&m.out.Comparisons})
		if m.stages.first("merge") {
			m.mark.Mark(name, "merge")
		}
		m.out.Pairs = append(m.out.Pairs, rows...)
		m.out.Finished++
		m.mark.Result(name, "joined", "rows="+strconv.Itoa(len(rows)))
		if m.out.Finished == m.workers {
			m.mark.Mark(name, "joined")
		}
	}
}

// nestedWorker is the one worker without the shuffle: it holds the whole left input and compares each
// right record with every left record as it arrives.
type nestedWorker struct {
	out  *Outcome
	mark Marker
	left []Rec
}

func (n *nestedWorker) Receive(_ string, msg any) {
	switch r := msg.(type) {
	case recordMsg:
		n.receive(r)
	case doneMsg:
		n.out.Finished++
		n.mark.Result(workerName(1), "joined", "rows="+strconv.Itoa(len(n.out.Pairs)))
		n.mark.Mark(workerName(1), "joined")
	}
}

func (n *nestedWorker) receive(r recordMsg) {
	if r.Left {
		n.left = append(n.left, r.Rec)
		n.out.PeakRecords[0] = max(n.out.PeakRecords[0], int64(len(n.left)))
		return
	}
	for _, l := range n.left {
		n.out.Comparisons++
		if l.Key == r.Rec.Key {
			n.out.Pairs = append(n.out.Pairs, Pair{Key: l.Key, Left: l.Val, Right: r.Rec.Val})
		}
	}
}

// stageMarks makes each stage tag appear once, at its first occurrence.
type stageMarks struct{ seen []string }

// first is true the first time it is asked about a tag.
func (s *stageMarks) first(tag string) bool {
	if slices.Contains(s.seen, tag) {
		return false
	}
	s.seen = append(s.seen, tag)
	return true
}

// Run registers the input and the workers, and has the input send every left record, then every right
// record, then a done message to each worker. The result fills in while the caller runs the world.
func Run(net Net, mark Marker, cfg Config, left, right []Rec) *Outcome {
	workers := cfg.Workers
	if !cfg.Merge {
		workers = 1
	}
	out := &Outcome{PeakRecords: make([]int64, workers)}
	stages := &stageMarks{}
	for i := 0; i < workers; i++ {
		if cfg.Merge {
			net.AddNode(workerName(i+1), &mergeWorker{index: i, workers: workers, out: out, mark: mark, stages: stages})
		} else {
			net.AddNode(workerName(i+1), &nestedWorker{out: out, mark: mark})
		}
	}
	mark.Mark(inputNode, "shuffle")
	for _, side := range []struct {
		left bool
		recs []Rec
	}{{true, left}, {false, right}} {
		for _, r := range side.recs {
			net.Send(inputNode, workerName(ownerOf(r.Key, workers)+1), recordMsg{Left: side.left, Rec: r})
		}
	}
	for i := 0; i < workers; i++ {
		net.Send(inputNode, workerName(i+1), doneMsg{})
	}
	return out
}

// Inputs draws the two inputs of a join from the seed's workload stream: the left input holds each key
// from 0 to n-1 once, in random order; the right input holds n records whose keys repeat at random.
func Inputs(r *sim.Rand, n int) (left, right []Rec) {
	keys := make([]int64, n)
	for i := range keys {
		keys[i] = int64(i)
	}
	r.Shuffle(n, func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
	for _, k := range keys {
		left = append(left, Rec{Key: k, Val: r.Between(1000, 9999)})
	}
	for i := 0; i < n; i++ {
		right = append(right, Rec{Key: r.Below(int64(n)), Val: r.Between(100, 999)})
	}
	return left, right
}

// LargestGroup is the most records, from both inputs together, that share one key: one worker must hold them all.
func LargestGroup(left, right []Rec) int64 {
	keys := make([]int64, 0, len(left)+len(right))
	for _, r := range left {
		keys = append(keys, r.Key)
	}
	for _, r := range right {
		keys = append(keys, r.Key)
	}
	slices.Sort(keys)
	best, run := int64(0), int64(0)
	for i, k := range keys {
		if i > 0 && k == keys[i-1] {
			run++
		} else {
			run = 1
		}
		best = max(best, run)
	}
	return best
}

// Scenario runs one config in a simulated world whose network keeps messages in order (every delay is 1 ms).
func Scenario(cfg Config) (*Outcome, *sim.World) { return scenarioCapped(cfg, 0) }

// scenarioCapped is Scenario with an event cap; 0 means the world's default.
func scenarioCapped(cfg Config, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(cfg.Seed, sim.Options{DelayLo: 1, DelayHi: 1, MaxEvents: maxEvents})
	left, right := Inputs(w.Stream("workload"), cfg.N)
	out := Run(w, w.Log, cfg, left, right)
	w.Run(10)
	return out, w
}

// SamePairs is true when both lists hold the same rows, whatever their order.
func SamePairs(a, b []Pair) bool {
	if len(a) != len(b) {
		return false
	}
	order := func(x, y Pair) int {
		for _, d := range []int64{x.Key - y.Key, x.Left - y.Left, x.Right - y.Right} {
			if d != 0 {
				return int(d)
			}
		}
		return 0
	}
	a, b = slices.Clone(a), slices.Clone(b)
	slices.SortFunc(a, order)
	slices.SortFunc(b, order)
	return slices.Equal(a, b)
}
