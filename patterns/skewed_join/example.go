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

// Rec is one record of an input: a join key (a book number) and a payload.
type Rec struct{ Key, Val int64 }

// Pair is one joined row: the key, the book payload and the loan payload.
type Pair struct{ Key, Left, Right int64 }

// Config is one join of a small input (one record per book) with a large one (one record per loan) over
// Workers workers. With Salt set, the input samples the loans, treats a key with a large share as hot, copies
// that book's record to every worker and deals its loans out across all workers; otherwise every record goes
// to the worker its key hashes to.
type Config struct {
	Seed       uint64
	Books      int
	Loans      int
	HotPerHund int64 // loans out of every hundred that borrow the one popular book
	Workers    int
	Salt       bool
}

// Outcome is what the workers did. It fills in as the simulation runs.
type Outcome struct {
	Load       []int64 // per worker: records received
	Sent       int64   // records sent over the network
	Replicated int64   // extra copies of book records sent to workers that did not own the key
	HotKeys    []int64 // keys the input treated as hot, in key order
	Pairs      []Pair  // joined rows, in the order workers produced them
	Finished   int     // workers that completed their share
}

const (
	inputNode    = "input"
	workHint     = "worker-"
	sampleStride = 4 // the input looks at every fourth loan
)

type recordMsg struct {
	Left bool
	Rec  Rec
}

type doneMsg struct{}

func workerName(i int) string { return workHint + strconv.Itoa(i) }

// ownerOf is the worker, from 0, that a key hashes to.
func ownerOf(key int64, workers int) int {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(key))
	sum := sha256.Sum256(buf[:])
	return int(binary.BigEndian.Uint64(sum[:8]) % uint64(workers))
}

// worker holds its share of both inputs and joins them when the input says it is done.
type worker struct {
	index       int
	workers     int
	out         *Outcome
	mark        Marker
	left, right []Rec
}

func (w *worker) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case recordMsg:
		if m.Left {
			w.left = append(w.left, m.Rec)
		} else {
			w.right = append(w.right, m.Rec)
		}
		w.out.Load[w.index]++
	case doneMsg:
		rows := joinRows(w.left, w.right)
		w.out.Pairs = append(w.out.Pairs, rows...)
		w.out.Finished++
		name := workerName(w.index + 1)
		w.mark.Result(name, "joined", "records="+strconv.FormatInt(w.out.Load[w.index], 10)+" rows="+strconv.Itoa(len(rows)))
		if w.out.Finished == w.workers {
			w.mark.Mark(name, "joined")
		}
	}
}

// joinRows pairs each loan with the book record of the same number.
func joinRows(books, loans []Rec) []Pair {
	books = slices.Clone(books)
	slices.SortFunc(books, func(a, b Rec) int { return int(a.Key - b.Key) })
	var rows []Pair
	for _, l := range loans {
		i, found := slices.BinarySearchFunc(books, l.Key, func(r Rec, k int64) int { return int(r.Key - k) })
		for ; found && i < len(books) && books[i].Key == l.Key; i++ {
			rows = append(rows, Pair{Key: l.Key, Left: books[i].Val, Right: l.Val})
		}
	}
	return rows
}

// hotKeys samples every sampleStride-th loan and names each key whose estimated count (the sample's count times
// the stride) is more than a fair share of the loans: loans divided by workers.
func hotKeys(loans []Rec, workers int) []int64 {
	var sample []int64
	for i := 0; i < len(loans); i += sampleStride {
		sample = append(sample, loans[i].Key)
	}
	slices.Sort(sample)
	var hot []int64
	for i := 0; i < len(sample); {
		j := i
		for j < len(sample) && sample[j] == sample[i] {
			j++
		}
		if (j-i)*sampleStride*workers > len(loans) {
			hot = append(hot, sample[i])
		}
		i = j
	}
	return hot
}

// router is the input's routing step: where each record goes.
type router struct {
	net     Net
	out     *Outcome
	workers int
	dealt   []int64 // per hot key, in out.HotKeys order: loans sent so far
}

func (r *router) send(worker int, left bool, rec Rec) {
	r.out.Sent++
	r.net.Send(inputNode, workerName(worker+1), recordMsg{Left: left, Rec: rec})
}

func (r *router) isHot(key int64) int { return slices.Index(r.out.HotKeys, key) }

// sendBook sends a book record to its worker, or to every worker when its key is hot.
func (r *router) sendBook(rec Rec) {
	if r.isHot(rec.Key) < 0 {
		r.send(ownerOf(rec.Key, r.workers), true, rec)
		return
	}
	for w := 0; w < r.workers; w++ {
		r.send(w, true, rec)
	}
	r.out.Replicated += int64(r.workers - 1)
}

// sendLoan sends a loan to its key's worker, or deals the loans of a hot key out across the workers in turn.
func (r *router) sendLoan(rec Rec) {
	h := r.isHot(rec.Key)
	if h < 0 {
		r.send(ownerOf(rec.Key, r.workers), false, rec)
		return
	}
	salt := int(r.dealt[h] % int64(r.workers))
	r.dealt[h]++
	r.send((ownerOf(rec.Key, r.workers)+salt)%r.workers, false, rec)
}

// Run registers the workers and has the input route every record, then tell each worker it is done.
// The result fills in while the caller runs the world.
func Run(net Net, mark Marker, cfg Config, books, loans []Rec) *Outcome {
	out := &Outcome{Load: make([]int64, cfg.Workers)}
	for i := 0; i < cfg.Workers; i++ {
		net.AddNode(workerName(i+1), &worker{index: i, workers: cfg.Workers, out: out, mark: mark})
	}
	r := &router{net: net, out: out, workers: cfg.Workers}
	if cfg.Salt {
		mark.Mark(inputNode, "sample")
		out.HotKeys = hotKeys(loans, cfg.Workers)
		r.dealt = make([]int64, len(out.HotKeys))
		mark.Result(inputNode, "hot keys", keysText(out.HotKeys))
	}
	mark.Mark(inputNode, "shuffle")
	for _, b := range books {
		r.sendBook(b)
	}
	for _, l := range loans {
		r.sendLoan(l)
	}
	for i := 0; i < cfg.Workers; i++ {
		net.Send(inputNode, workerName(i+1), doneMsg{})
	}
	return out
}

func keysText(keys []int64) string {
	if len(keys) == 0 {
		return "none"
	}
	s := ""
	for i, k := range keys {
		if i > 0 {
			s += " "
		}
		s += strconv.FormatInt(k, 10)
	}
	return s
}

// Inputs draws the two inputs from the seed's workload stream: one record per book, in random order, and the
// loans, of which HotPerHund in every hundred borrow one popular book and the rest borrow any book at random.
func Inputs(r *sim.Rand, cfg Config) (books, loans []Rec) {
	keys := make([]int64, cfg.Books)
	for i := range keys {
		keys[i] = int64(i)
	}
	r.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
	for _, k := range keys {
		books = append(books, Rec{Key: k, Val: r.Between(1000, 9999)})
	}
	popular := r.Below(int64(cfg.Books))
	for i := 0; i < cfg.Loans; i++ {
		key := r.Below(int64(cfg.Books))
		if r.Below(100) < cfg.HotPerHund {
			key = popular
		}
		loans = append(loans, Rec{Key: key, Val: r.Between(100, 999)})
	}
	return books, loans
}

// AllPairs checks every book against every loan: the plain definition of the join.
func AllPairs(books, loans []Rec) []Pair {
	var rows []Pair
	for _, b := range books {
		for _, l := range loans {
			if b.Key == l.Key {
				rows = append(rows, Pair{Key: b.Key, Left: b.Val, Right: l.Val})
			}
		}
	}
	return rows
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

const runUntilMs = 10000

// Scenario runs one config in a simulated world whose network keeps messages in order (every delay is 1 ms).
func Scenario(cfg Config, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(cfg.Seed, sim.Options{DelayLo: 1, DelayHi: 1, MaxEvents: maxEvents})
	books, loans := Inputs(w.Stream("workload"), cfg)
	out := Run(w, w.Log, cfg, books, loans)
	w.Run(runUntilMs)
	return out, w
}
