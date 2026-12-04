package main

import (
	"cmp"
	"slices"

	"github.com/ljammula/software-design-patterns/sim"
)

// Net is the network the example needs.
type Net interface {
	Send(from, to string, msg any)
	AddNode(name string, h sim.Handler)
}

// Clock is the timer source the example needs. NodeNow is a node's own reading of time, which may be skewed.
type Clock interface {
	NodeNow(node string) int64
	After(node string, ms int64, fn func())
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Node names. Each relative edits the guest list on the copy next to them.
const (
	auntNode   = "aunt"
	cousinNode = "cousin"
	copy1      = "r1"
	copy2      = "r2"
	auntMeal   = "fish"
	cousinMeal = "veg"
)

var copyNames = [2]string{copy1, copy2}

// Timing, in ms.
const (
	gossipEveryMs = 50
	gossipUntilMs = 380
	finalAtMs     = 450
)

// Config chooses how the copies keep an entry (version vectors, or the later wall-clock stamp) and when the cousin
// edits. The aunt always edits at time 0.
type Config struct {
	VersionVectors bool
	CousinAtMs     int64
}

// Outcome is what the copies and the two relatives saw. It fills in as the simulation runs.
type Outcome struct {
	AuntAcked, CousinAcked bool
	AuntHeld, CousinHeld   []string // what the copy held when it took each edit
	Final                  [2][]string
	Settled                bool
}

// Conflict is true when a copy ended holding more than one value for the entry, which is how it tells a reader that
// edits were concurrent.
func (o Outcome) Conflict() bool { return len(o.Final[0]) > 1 || len(o.Final[1]) > 1 }

type putReq struct{ Value string }

type putAck struct{ Held []string }

type gossip struct{ State any }

// store is how a copy keeps the one guest-list entry.
type store interface {
	put(copyName string, wallClock int64, value string)
	state() any
	merge(remote any) bool
	values() []string
}

// lastWriterWins keeps the value with the later wall-clock stamp, ties going to the higher copy name.
type lastWriterWins struct {
	value string
	stamp int64
	by    string
}

type stamped struct {
	Value string
	Stamp int64
	By    string
}

func (s *lastWriterWins) put(copyName string, wallClock int64, value string) {
	s.value, s.stamp, s.by = value, wallClock, copyName
}

func (s *lastWriterWins) state() any { return stamped{s.value, s.stamp, s.by} }

func (s *lastWriterWins) merge(remote any) bool {
	r := remote.(stamped)
	if r.Stamp < s.stamp || (r.Stamp == s.stamp && r.By <= s.by) {
		return false
	}
	s.value, s.stamp, s.by = r.Value, r.Stamp, r.By
	return true
}

func (s *lastWriterWins) values() []string {
	if s.value == "" {
		return nil
	}
	return []string{s.value}
}

// Vector counts the edits each copy has taken into a value, indexed like copyNames.
// It has two slots because the example has two copies: a deliberate simplification, since a real vector has
// one slot per replica that can edit.
type Vector [2]int64

// Sibling is one value with the version vector of the edit that made it.
type Sibling struct {
	Value string
	VV    Vector
}

// dominates is true when a has seen every edit b has, and more.
func dominates(a, b Vector) bool {
	return a != b && a[0] >= b[0] && a[1] >= b[1]
}

// versionVectors keeps every value that no other value has seen. Two edits that did not see each other stay as siblings.
type versionVectors struct {
	self int
	sibs []Sibling
}

func (s *versionVectors) put(_ string, _ int64, value string) {
	var vv Vector
	for _, sib := range s.sibs {
		vv[0], vv[1] = max(vv[0], sib.VV[0]), max(vv[1], sib.VV[1])
	}
	vv[s.self]++
	s.sibs = []Sibling{{Value: value, VV: vv}}
}

func (s *versionVectors) state() any { return slices.Clone(s.sibs) }

func (s *versionVectors) merge(remote any) bool {
	all := append(slices.Clone(s.sibs), remote.([]Sibling)...)
	var kept []Sibling
	for _, a := range all {
		if !survives(all, a) {
			continue
		}
		if !slices.ContainsFunc(kept, func(k Sibling) bool { return k.VV == a.VV }) {
			kept = append(kept, a)
		}
	}
	slices.SortFunc(kept, func(a, b Sibling) int { return cmp.Compare(a.Value, b.Value) })
	changed := !slices.Equal(kept, s.sibs)
	s.sibs = kept
	return changed
}

// survives is true when no other sibling has seen sibling a's edit.
func survives(all []Sibling, a Sibling) bool {
	return !slices.ContainsFunc(all, func(b Sibling) bool { return dominates(b.VV, a.VV) })
}

func (s *versionVectors) values() []string {
	out := make([]string, len(s.sibs))
	for i, sib := range s.sibs {
		out[i] = sib.Value
	}
	return out
}

// replica is one copy of the guest list. It takes edits from the relative next to it and swaps its state with the
// other copy every gossipEveryMs.
type replica struct {
	name  string
	peer  string
	net   Net
	clock Clock
	mark  Marker
	store store
}

func (r *replica) Receive(from string, msg any) {
	switch m := msg.(type) {
	case putReq:
		held := r.store.values()
		r.store.put(r.name, r.clock.NodeNow(r.name), m.Value)
		r.net.Send(r.name, from, putAck{Held: held})
	case gossip:
		if r.store.merge(m.State) {
			r.mark.Mark(r.name, "merge")
		}
	}
}

func (r *replica) tick(at int64) {
	r.net.Send(r.name, r.peer, gossip{State: r.store.state()})
	if at+gossipEveryMs <= gossipUntilMs {
		r.clock.After(r.name, gossipEveryMs, func() { r.tick(at + gossipEveryMs) })
	}
}

// relative edits the entry once, on the copy next to them.
type relative struct {
	name  string
	copy  string
	meal  string
	net   Net
	mark  Marker
	acked func(held []string)
}

func (c *relative) edit() {
	c.mark.Mark(c.name, "write")
	c.net.Send(c.name, c.copy, putReq{Value: c.meal})
}

func (c *relative) Receive(_ string, msg any) {
	if m, ok := msg.(putAck); ok {
		c.acked(m.Held)
		c.mark.Mark(c.name, "write_acked")
	}
}

func newStore(cfg Config, i int) store {
	if cfg.VersionVectors {
		return &versionVectors{self: i}
	}
	return &lastWriterWins{}
}

// Run registers the two copies and the two relatives, schedules the edits, the state swaps and the final reading of
// both copies. The result fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{}
	stores := [2]store{newStore(cfg, 0), newStore(cfg, 1)}
	for i, name := range copyNames {
		r := &replica{name: name, peer: copyNames[1-i], net: net, clock: clock, mark: mark, store: stores[i]}
		net.AddNode(name, r)
		clock.After(name, gossipEveryMs, func() { r.tick(gossipEveryMs) })
		clock.After(name, finalAtMs, func() {
			out.Final[i], out.Settled = stores[i].values(), true
			mark.Mark(name, "settled")
		})
	}
	aunt := &relative{name: auntNode, copy: copy1, meal: auntMeal, net: net, mark: mark,
		acked: func(held []string) { out.AuntAcked, out.AuntHeld = true, held }}
	cousin := &relative{name: cousinNode, copy: copy2, meal: cousinMeal, net: net, mark: mark,
		acked: func(held []string) { out.CousinAcked, out.CousinHeld = true, held }}
	net.AddNode(auntNode, aunt)
	net.AddNode(cousinNode, cousin)
	clock.After(auntNode, 0, aunt.edit)
	clock.After(cousinNode, cfg.CousinAtMs, cousin.edit)
	return out
}

// Scenario runs one config in a simulated world with these faults.
func Scenario(seed uint64, cfg Config, faults []sim.Fault, runUntil int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntil)
	return out, w
}
