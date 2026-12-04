package main

import (
	"github.com/ljammula/software-design-patterns/sim"
)

// Net is the network the example needs.
type Net interface {
	Send(from, to string, msg any)
	AddNode(name string, h sim.Handler)
}

// Clock gives each node its own reading of the time and its own timers.
type Clock interface {
	NodeNow(node string) int64
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Config chooses whether the storage server checks the number that comes with each write. Every write
// carries its holder's grant number either way; without Fence the storage server ignores it, and the
// invariant check uses it to tell which holder is newer.
type Config struct{ Fence bool }

// Grant is what the lock service recorded when it gave the lock out: to whom, with which number,
// when, and when that lease ends by the lock service's own clock.
type Grant struct {
	Holder  string
	Token   int64
	At      int64
	Expires int64
}

// Applied is one write the storage server kept: who sent it, the number it carried, when it was applied,
// and the grant behind it (when it was given and when it ended), copied from the lock service's record.
type Applied struct {
	Holder    string
	Token     int64
	At        int64
	GrantedAt int64
	LeaseEnd  int64
}

// Outcome is what the storage server did. It fills in as the simulation runs.
type Outcome struct {
	Grants     []Grant   // in the order the lock service gave them
	Applied    []Applied // in the order the storage server applied them
	Rejected   int
	GaveUp     int   // holders that saw their lease run out before they wrote
	TokenBytes int64 // bytes stored beside the records to hold their tokens
}

const (
	leaseMs       = 100 // how long the lock service lets a holder keep the lock
	checkAfterMs  = 10  // a holder checks its lease this long after the grant arrives
	prepareMs     = 25  // then spends this long preparing the write before it sends
	secondStartMs = 95  // editor-b asks this late, just before editor-a's lease would end
	tokenBytes    = 8   // size of a token stored beside a record
	lockService   = "locks"
	storageServer = "store"
	firstHolder   = "editor-a"
	secondHolder  = "editor-b"
	firstStartMs  = 0
)

type acquire struct{}

type grant struct{ Token int64 }

type write struct {
	Holder string
	Token  int64
}

type writeReply struct{ Applied bool }

// lockServer grants the lock to one holder at a time, for leaseMs, and numbers each grant.
type lockServer struct {
	out     *Outcome
	net     Net
	clock   Clock
	mark    Marker
	queue   []string
	token   int64
	expires int64
	armed   bool
}

func (l *lockServer) Receive(from string, msg any) {
	if _, ok := msg.(acquire); ok {
		l.queue = append(l.queue, from)
		l.tryGrant()
	}
}

func (l *lockServer) tryGrant() {
	if len(l.queue) == 0 {
		return
	}
	now := l.clock.NodeNow(lockService)
	if now < l.expires {
		if !l.armed {
			l.armed = true
			l.clock.After(lockService, l.expires-now, func() { l.armed = false; l.tryGrant() })
		}
		return
	}
	next := l.queue[0]
	l.queue = l.queue[1:]
	l.token++
	l.expires = now + leaseMs
	l.out.Grants = append(l.out.Grants, Grant{Holder: next, Token: l.token, At: now, Expires: l.expires})
	l.mark.Mark(lockService, "granted")
	l.net.Send(lockService, next, grant{Token: l.token})
}

// storageNode keeps writes in arrival order. With fence set it refuses a token below the highest it has seen.
type storageNode struct {
	clock   Clock
	net     Net
	mark    Marker
	fence   bool
	highest int64
	out     *Outcome
	name    string
}

func (s *storageNode) Receive(from string, msg any) {
	w, ok := msg.(write)
	if !ok {
		return
	}
	if s.fence && w.Token < s.highest {
		s.out.Rejected++
		s.mark.Mark(s.name, "write_rejected")
		s.net.Send(s.name, from, writeReply{Applied: false})
		return
	}
	s.highest = max(s.highest, w.Token)
	s.out.Applied = append(s.out.Applied, s.record(w))
	if s.fence {
		s.out.TokenBytes += tokenBytes
	}
	s.mark.Mark(s.name, "write_applied")
	s.net.Send(s.name, from, writeReply{Applied: true})
}

// record notes a write as applied now, with the grant it came from.
func (s *storageNode) record(w write) Applied {
	a := Applied{Holder: w.Holder, Token: w.Token, At: s.clock.NodeNow(s.name)}
	for _, g := range s.out.Grants {
		if g.Holder == w.Holder && g.Token == w.Token {
			a.GrantedAt, a.LeaseEnd = g.At, g.Expires
		}
	}
	return a
}

// holder asks for the lock, checks its lease once, prepares a write, and sends it.
// It never looks at its lease again after the check: a freeze between the check and the send goes unnoticed.
type holder struct {
	name        string
	net         Net
	clock       Clock
	mark        Marker
	out         *Outcome
	token       int64
	requestedAt int64
	leaseEnd    int64
}

func (h *holder) start() {
	h.requestedAt = h.clock.NodeNow(h.name)
	h.net.Send(h.name, lockService, acquire{})
}

func (h *holder) Receive(_ string, msg any) {
	if g, ok := msg.(grant); ok {
		h.token = g.Token
		// Counted from the request, so the holder's lease never ends later than the server's.
		h.leaseEnd = h.requestedAt + leaseMs
		h.clock.After(h.name, checkAfterMs, h.check)
	}
}

func (h *holder) check() {
	if h.clock.NodeNow(h.name) >= h.leaseEnd {
		h.out.GaveUp++
		return
	}
	h.clock.After(h.name, prepareMs, h.send)
}

func (h *holder) send() {
	h.mark.Mark(h.name, "write_sent")
	h.net.Send(h.name, storageServer, write{Holder: h.name, Token: h.token})
}

// Run registers the lock service, the storage server and two editors. editor-a asks first and
// editor-b asks at 95 ms, so b is granted the lock once a's lease has run out.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	net.AddNode(lockService, &lockServer{out: out, net: net, clock: clock, mark: mark})
	net.AddNode(storageServer, &storageNode{clock: clock, net: net, mark: mark, fence: cfg.Fence, out: out, name: storageServer})
	for _, h := range []struct {
		name  string
		start int64
	}{{firstHolder, firstStartMs}, {secondHolder, secondStartMs}} {
		e := &holder{name: h.name, net: net, clock: clock, mark: mark, out: out}
		net.AddNode(h.name, e)
		clock.After(h.name, h.start, e.start)
	}
	return out
}

// Correct is the one invariant: no write from an expired holder is applied after a newer holder's write.
// A write is from an expired holder when it is applied at or after the end of its grant's lease; a holder
// is newer when the lock service gave it the lock later. The test uses the lock service's record of
// grants and times, not the token numbers, so a lock service that reused a number would still be caught.
func Correct(o Outcome) bool {
	for j, late := range o.Applied {
		if late.At < late.LeaseEnd {
			continue
		}
		for _, earlier := range o.Applied[:j] {
			if earlier.GrantedAt > late.GrantedAt {
				return false
			}
		}
	}
	return true
}

// scenarioFaults freeze editor-a for 300 ms starting after it checked its lease and before it sends.
func scenarioFaults() []sim.Fault {
	return []sim.Fault{sim.Pause(firstHolder, 30, 330)}
}

// Scenario runs one config in a world where every message takes 5 ms, with those faults.
func Scenario(seed uint64, cfg Config) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{DelayLo: 5, DelayHi: 5, Faults: scenarioFaults()})
	out := Run(w, w, w.Log, cfg)
	w.Run(1000)
	return out, w
}
