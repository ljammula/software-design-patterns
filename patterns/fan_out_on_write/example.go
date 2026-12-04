package main

import (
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

// Notice is one alert posted to a channel at At ms. Notices are numbered 1, 2, ... in time order.
type Notice struct {
	At      int64
	Channel int
}

// ReadAt is one resident opening their inbox at At ms. The inbox shows the newest notices of the channels
// the resident follows.
type ReadAt struct {
	At         int64
	Subscriber int
}

// Config is one run. Subscribers residents each follow followsEach of Channels channels. Channel 0 has Big
// followers, who all follow it; the other channels share the rest. Without Push, opening an inbox asks each
// followed channel for its newest notices and merges them. With Push, every notice is also copied into the inbox
// of each follower when it is posted, and opening an inbox reads that one list.
type Config struct {
	Push        bool
	Subscribers int
	Channels    int
	Big         int
	Notices     []Notice
	Reads       []ReadAt
}

const (
	followsEach = 3 // channels each resident follows
	showLatest  = 5 // notices an inbox shows
)

// follows lists the channels a subscriber follows: channel 0 for the first Big subscribers, plus consecutive
// channels from 1 to Channels-1, so every subscriber follows followsEach distinct channels. It needs at least
// followsEach channels besides channel 0.
func follows(cfg Config, sub int) []int {
	others := cfg.Channels - 1
	if sub < cfg.Big {
		return []int{0, 1 + sub%others, 1 + (sub+1)%others}
	}
	return []int{1 + sub%others, 1 + (sub+1)%others, 1 + (sub+2)%others}
}

// followers lists, for each channel, the subscribers who follow it, in subscriber order.
func followers(cfg Config) [][]int {
	out := make([][]int, cfg.Channels)
	for s := 0; s < cfg.Subscribers; s++ {
		for _, c := range follows(cfg, s) {
			out[c] = append(out[c], s)
		}
	}
	return out
}

// Outcome is what the run came to. It fills in as the simulation runs.
type Outcome struct {
	Notices      int
	Reads        int // inbox views answered
	CorrectReads int // views whose answer was the newest notices at the moment of asking
	Lookups      int64
	Writes       int64
	LargestBurst int64 // most store writes caused by one notice
	posted       [][]int
}

const (
	publisherNode = "publisher"
	readerNode    = "reader"
	serviceNode   = "service"
	storeNode     = "store"
)

type noticeMsg struct{ ID, Channel int }

type readMsg struct{ Req, Subscriber int }

type appendChannel struct{ ID, Channel int }

type appendInbox struct{ ID, Subscriber int }

type queryChannel struct{ Req, Channel int }

type queryInbox struct{ Req, Subscriber int }

// listResp carries the newest notices of one channel or one inbox, oldest first.
type listResp struct {
	Req int
	IDs []int
}

type readResp struct {
	Req int
	IDs []int
}

// newest returns the last showLatest ids of a list that grows at the end.
func newest(ids []int) []int {
	return slices.Clone(ids[max(len(ids)-showLatest, 0):])
}

// mergeNewest returns the showLatest highest ids among the lists, newest first.
func mergeNewest(lists ...[]int) []int {
	all := slices.Concat(lists...)
	slices.SortFunc(all, func(a, b int) int { return b - a })
	return all[:min(len(all), showLatest)]
}

// store holds one list of notices per channel and one inbox per subscriber, and counts every operation.
type store struct {
	net      Net
	out      *Outcome
	channels [][]int
	inboxes  [][]int
}

func (s *store) Receive(from string, msg any) {
	switch m := msg.(type) {
	case appendChannel:
		s.channels[m.Channel] = append(s.channels[m.Channel], m.ID)
		s.out.Writes++
	case appendInbox:
		s.inboxes[m.Subscriber] = append(s.inboxes[m.Subscriber], m.ID)
		s.out.Writes++
	case queryChannel:
		s.out.Lookups++
		s.net.Send(storeNode, from, listResp{Req: m.Req, IDs: newest(s.channels[m.Channel])})
	case queryInbox:
		s.out.Lookups++
		s.net.Send(storeNode, from, listResp{Req: m.Req, IDs: newest(s.inboxes[m.Subscriber])})
	}
}

// partial is a view being put together from the replies still to come.
type partial struct {
	need  int
	lists [][]int
}

// service posts notices and builds each inbox view.
type service struct {
	net       Net
	mark      Marker
	cfg       Config
	out       *Outcome
	followers [][]int
	pending   map[int]*partial
	stored    bool
}

func (s *service) Receive(_ string, msg any) {
	switch m := msg.(type) {
	case noticeMsg:
		s.post(m)
	case readMsg:
		s.open(m)
	case listResp:
		p := s.pending[m.Req]
		p.lists = append(p.lists, m.IDs)
		if len(p.lists) == p.need {
			delete(s.pending, m.Req)
			s.net.Send(serviceNode, readerNode, readResp{Req: m.Req, IDs: mergeNewest(p.lists...)})
		}
	}
}

// post writes the notice to its channel and, with Push, copies it into each follower's inbox.
func (s *service) post(n noticeMsg) {
	s.net.Send(serviceNode, storeNode, appendChannel{ID: n.ID, Channel: n.Channel})
	burst := int64(1)
	if s.cfg.Push {
		for _, sub := range s.followers[n.Channel] {
			s.net.Send(serviceNode, storeNode, appendInbox{ID: n.ID, Subscriber: sub})
			burst++
		}
	}
	s.out.LargestBurst = max(s.out.LargestBurst, burst)
	if !s.stored {
		s.stored = true
		s.mark.Mark(serviceNode, "stored")
	}
}

// open starts a view. The pending entry is made before any query goes out, so a reply can never arrive first.
func (s *service) open(r readMsg) {
	if s.cfg.Push {
		s.pending[r.Req] = &partial{need: 1}
		s.net.Send(serviceNode, storeNode, queryInbox{Req: r.Req, Subscriber: r.Subscriber})
		return
	}
	channels := follows(s.cfg, r.Subscriber)
	s.pending[r.Req] = &partial{need: len(channels)}
	for _, c := range channels {
		s.net.Send(serviceNode, storeNode, queryChannel{Req: r.Req, Channel: c})
	}
}

// publisher sends the notices on schedule and remembers which channel each belongs to.
type publisher struct {
	net  Net
	mark Marker
	out  *Outcome
}

func (p *publisher) post(id int, n Notice) {
	if id == 1 {
		p.mark.Mark(publisherNode, "notice")
	}
	p.out.posted[n.Channel] = append(p.out.posted[n.Channel], id)
	p.out.Notices++
	p.net.Send(publisherNode, serviceNode, noticeMsg{ID: id, Channel: n.Channel})
}

func (p *publisher) Receive(string, any) {}

// reader opens inboxes on schedule and checks each answer against the notices posted when it asked.
type reader struct {
	net  Net
	mark Marker
	cfg  Config
	out  *Outcome
	want map[int][]int
}

func (r *reader) open(req int, a ReadAt) {
	if req == 1 {
		r.mark.Mark(readerNode, "read")
	}
	var lists [][]int
	for _, c := range follows(r.cfg, a.Subscriber) {
		lists = append(lists, r.out.posted[c])
	}
	r.want[req] = mergeNewest(lists...)
	r.net.Send(readerNode, serviceNode, readMsg{Req: req, Subscriber: a.Subscriber})
}

func (r *reader) Receive(_ string, msg any) {
	resp, ok := msg.(readResp)
	if !ok {
		return
	}
	r.out.Reads++
	if slices.Equal(resp.IDs, r.want[resp.Req]) {
		r.out.CorrectReads++
	}
	if r.out.Reads == 1 {
		r.mark.Mark(readerNode, "answered")
	}
}

// Run registers the nodes and schedules every notice and every read. The result fills in while the caller runs
// the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{posted: make([][]int, cfg.Channels)}
	net.AddNode(storeNode, &store{net: net, out: out, channels: make([][]int, cfg.Channels), inboxes: make([][]int, cfg.Subscribers)})
	net.AddNode(serviceNode, &service{net: net, mark: mark, cfg: cfg, out: out, followers: followers(cfg), pending: map[int]*partial{}})
	pub := &publisher{net: net, mark: mark, out: out}
	net.AddNode(publisherNode, pub)
	rd := &reader{net: net, mark: mark, cfg: cfg, out: out, want: map[int][]int{}}
	net.AddNode(readerNode, rd)
	for i, n := range cfg.Notices {
		clock.After(publisherNode, n.At, func() { pub.post(i+1, n) })
	}
	for i, a := range cfg.Reads {
		clock.After(readerNode, a.At, func() { rd.open(i+1, a) })
	}
	return out
}

// Scenario runs one config in a fresh world with no faults: the follower counts and the read rate are the
// stress. The cap is the event cap, 0 for the world's default.
func Scenario(seed uint64, cfg Config, runUntilMs, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(runUntilMs)
	return out, w
}
