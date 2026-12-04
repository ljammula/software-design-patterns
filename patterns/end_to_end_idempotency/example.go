package main

import (
	"encoding/json"
	"slices"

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

// Store is the logbook's disk: pages written, read and made durable.
type Store interface {
	Write(page int64, data []byte) error
	Read(page int64) ([]byte, bool, error)
	Sync() error
}

// Config is one run: the hiker logs each of Intents kilometres once. With Dedup set, the logbook stores each
// request id in the same write as the new total and answers a repeat from what it stored.
type Config struct {
	Intents []int64
	Dedup   bool
}

// Outcome is what happened. It fills in as the simulation runs; Final and Stored are read from the disk afterwards.
type Outcome struct {
	Applied  int64 // requests the logbook added to the total
	Repeats  int64 // requests answered from a stored reply
	Acked    int64 // intents the app got an answer for
	Resends  int64 // requests the app sent again after a timeout
	Final    int64 // the total on the disk when the run ended
	Stored   int64 // request ids on the disk when the run ended
	Intended int64 // the sum of the distinct intents
}

const (
	phoneNode     = "phone"
	logbookNode   = "logbook"
	pageNo        = 0
	intentGapMs   = 500 // one intent every 500 ms
	attemptMs     = 80  // the app resends after this long without an answer
	maxAttempts   = 10
	applyToAnswer = 20 // the logbook answers this long after it stores a request
	tailMs        = 1500
)

type addReq struct {
	ID int64
	Km int64
}

// addResp answers a request. Failed means the logbook could not store it or could not read its page, so
// nothing changed and the app should send it again.
type addResp struct {
	ID     int64
	Total  int64
	Failed bool
}

// reply is a stored answer: the total after request ID was applied.
type reply struct {
	ID    int64 `json:"id"`
	Total int64 `json:"total"`
}

// page is the logbook's whole durable state: one page holds the total and the stored replies together.
type page struct {
	Total int64   `json:"total"`
	Seen  []reply `json:"seen,omitempty"`
}

// decode reads a stored page. A page that was never written is the empty page; one that does not parse is an error.
func decode(data []byte, ok bool) (page, error) {
	var p page
	if !ok {
		return p, nil
	}
	err := json.Unmarshal(data, &p)
	return p, err
}

// logbook adds kilometres to the total. State is in memory and on the disk; a crash loses the memory and
// Restart reads the disk back. It serves only while it holds a page it read and decoded without error.
type logbook struct {
	net     Net
	clock   Clock
	mark    Marker
	store   Store
	cfg     Config
	out     *Outcome
	st      page
	ready   bool
	marshal func(any) ([]byte, error)
}

// load reads the page back; on any error the logbook stays not ready and keeps nothing it could not read.
func (l *logbook) load() error {
	l.ready = false
	data, ok, err := l.store.Read(pageNo)
	if err != nil {
		return err
	}
	st, err := decode(data, ok)
	if err != nil {
		return err
	}
	l.st, l.ready = st, true
	return nil
}

func (l *logbook) Restart() { _ = l.load() }

func (l *logbook) refuse(from string, id int64) {
	l.net.Send(logbookNode, from, addResp{ID: id, Failed: true})
}

func (l *logbook) Receive(from string, msg any) {
	req, ok := msg.(addReq)
	if !ok {
		return
	}
	if !l.ready && l.load() != nil {
		l.refuse(from, req.ID)
		return
	}
	if l.cfg.Dedup {
		if i := slices.IndexFunc(l.st.Seen, func(r reply) bool { return r.ID == req.ID }); i >= 0 {
			l.out.Repeats++
			l.mark.Mark(logbookNode, "repeat")
			l.net.Send(logbookNode, from, addResp{ID: req.ID, Total: l.st.Seen[i].Total})
			return
		}
	}
	l.apply(from, req)
}

// apply builds the new state in a copy, writes and syncs it, and only then replaces the logbook's own state. With
// Dedup, the request id goes into the same page, so one write makes the effect and the record of it durable together.
func (l *logbook) apply(from string, req addReq) {
	next := page{Total: l.st.Total + req.Km, Seen: slices.Clone(l.st.Seen)}
	if l.cfg.Dedup {
		next.Seen = append(next.Seen, reply{ID: req.ID, Total: next.Total})
	}
	data, err := l.marshal(next)
	if err != nil || l.store.Write(pageNo, data) != nil || l.store.Sync() != nil {
		l.refuse(from, req.ID) // nothing durable changed, and l.st is untouched
		return
	}
	l.st = next
	l.out.Applied++
	l.mark.Mark(logbookNode, "apply")
	l.clock.After(logbookNode, applyToAnswer, func() { l.net.Send(logbookNode, from, addResp{ID: req.ID, Total: next.Total}) })
}

// app sends one request per intent and resends it until it hears back or runs out of attempts.
type app struct {
	net   Net
	clock Clock
	mark  Marker
	cfg   Config
	out   *Outcome
	done  []bool
}

func (a *app) send(i, attempt int) {
	if a.done[i] || attempt > maxAttempts {
		return
	}
	if attempt == 1 {
		a.mark.Mark(phoneNode, "send")
	} else {
		a.out.Resends++
		a.mark.Mark(phoneNode, "retry")
	}
	a.net.Send(phoneNode, logbookNode, addReq{ID: int64(i + 1), Km: a.cfg.Intents[i]})
	a.clock.After(phoneNode, attemptMs, func() { a.send(i, attempt+1) })
}

func (a *app) Receive(_ string, msg any) {
	resp, ok := msg.(addResp)
	if !ok || resp.Failed || a.done[resp.ID-1] {
		return
	}
	a.done[resp.ID-1] = true
	a.out.Acked++
}

// Run registers the app and the logbook and schedules one intent every intentGapMs. The result fills in while
// the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, store Store, cfg Config) *Outcome {
	out := &Outcome{}
	for _, km := range cfg.Intents {
		out.Intended += km
	}
	l := &logbook{net: net, clock: clock, mark: mark, store: store, cfg: cfg, out: out, ready: true, marshal: json.Marshal}
	a := &app{net: net, clock: clock, mark: mark, cfg: cfg, out: out, done: make([]bool, len(cfg.Intents))}
	net.AddNode(logbookNode, l)
	net.AddNode(phoneNode, a)
	for i := range cfg.Intents {
		clock.After(phoneNode, int64(i)*intentGapMs, func() { a.send(i, 1) })
	}
	return out
}

// HorizonMs is how long a world runs so that every intent has had all its attempts.
func HorizonMs(cfg Config) int64 { return int64(len(cfg.Intents))*intentGapMs + tailMs }

// Scenario runs one config in a simulated world with the given faults, then reads what is durable on the logbook's disk.
func Scenario(seed uint64, cfg Config, faults []sim.Fault) (*Outcome, *sim.World) {
	return scenarioCapped(seed, cfg, faults, 0)
}

// scenarioCapped is Scenario with an event cap; 0 means the world's default.
func scenarioCapped(seed uint64, cfg Config, faults []sim.Fault, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults, MaxEvents: maxEvents})
	out := Run(w, w, w.Log, w.Disk(logbookNode), cfg)
	w.Run(HorizonMs(cfg))
	data, ok := w.Disk(logbookNode).Durable()[pageNo]
	final, err := decode(data, ok)
	out.Final, out.Stored = final.Total, int64(len(final.Seen))
	if err != nil {
		out.Final = -1 // an unreadable page is never the right total
	}
	return out, w
}
