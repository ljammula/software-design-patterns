package sim

import "fmt"

const maxRunUntil = 1 << 40

// DefaultMaxEvents is the event cap when Options.MaxEvents is zero.
const DefaultMaxEvents = 200000

// Options configure a World.
type Options struct {
	DelayLo, DelayHi int64 // message delay range in ms; 1..10 when both are zero
	Faults           []Fault
	TornPages        bool
	MaxEvents        int64 // events Run processes before it stops and reports Overflow; 0 means DefaultMaxEvents
}

// World is one deterministic simulation: a queue of events, a log and counters.
type World struct {
	opts    Options
	now     int64
	q       eventQueue
	cur     item // the event being run
	streams map[string]*Rand
	nodes   map[string]*node
	disks   map[string]*Disk
	seed    uint64

	processed int64
	overflow  bool

	Log     *Log
	Metrics *Metrics
}

// NewWorld builds a world from a seed and options and queues the fault events.
func NewWorld(seed uint64, opts Options) *World {
	if opts.DelayLo == 0 && opts.DelayHi == 0 {
		opts.DelayLo, opts.DelayHi = 1, 10
	}
	if opts.MaxEvents == 0 {
		opts.MaxEvents = DefaultMaxEvents
	}
	if opts.DelayLo < 0 || opts.DelayLo > opts.DelayHi {
		panic(badRange(opts.DelayLo, opts.DelayHi))
	}
	w := &World{
		opts:    opts,
		seed:    seed,
		streams: map[string]*Rand{},
		nodes:   map[string]*node{},
		disks:   map[string]*Disk{},
		Metrics: &Metrics{},
	}
	w.Log = &Log{now: w.Now}
	w.scheduleFaults()
	return w
}

// Processed is the number of events Run has processed.
func (w *World) Processed() int64 { return w.processed }

// Overflow is true when Run stopped at the event cap with events still due.
func (w *World) Overflow() bool { return w.overflow }

// Now is the virtual time in ms.
func (w *World) Now() int64 { return w.now }

// Stream returns the random stream with this name, creating it on first use.
func (w *World) Stream(name string) *Rand {
	r, ok := w.streams[name]
	if !ok {
		r = newRand(w.seed, name)
		w.streams[name] = r
	}
	return r
}

// Run processes events in order until the queue is empty or the next event is after until,
// then advances the clock to until, so until becomes the clock value. It panics when until is
// above maxRunUntil, which guards against sentinel values and overflow.
func (w *World) Run(until int64) {
	if until > maxRunUntil {
		panic(fmt.Sprintf("sim: Run until=%d is above the limit %d", until, int64(maxRunUntil)))
	}
	for w.q.len() > 0 && w.q.nextAt() <= until {
		if w.processed >= w.opts.MaxEvents {
			w.overflow = true
			break
		}
		w.processed++
		it := w.q.pop()
		w.now = it.at
		w.cur = it
		it.fn()
	}
	w.now = max(w.now, until)
	w.Metrics.Set("virtual_ms", w.now)
}

func badRange(lo, hi int64) string {
	return fmt.Sprintf("sim: delay range needs 0 <= lo <= hi, got lo=%d hi=%d", lo, hi)
}
