package main

import (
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

// Config picks how the phone words the change. With Absolute false it sends "add 5 minutes"; with Absolute true
// it sends "set the time to the planned total". Both resend the same request when no answer arrives.
type Config struct{ Absolute bool }

// Zone is one greenhouse zone's watering time, as it started and as it ended.
type Zone struct {
	Name    string
	Before  int64 // minutes at the start
	Target  int64 // minutes after the change is made once
	Value   int64 // minutes at the end
	Applied int   // times the controller made the change
	Acked   bool  // the phone received an answer
	GaveUp  bool  // the phone sent every try and heard nothing
}

// Outcome is what the controllers and the phone ended with. It fills in as the simulation runs.
type Outcome struct {
	Zones  []Zone
	DoneAt int64 // when the phone stopped working on the last zone
}

const (
	phone      = "phone"
	stepMin    = 5  // the change the gardener wants in every zone
	retryMs    = 60 // the phone resends after this long without an answer
	maxTries   = 4  // sends in all: the first and three resends
	firstTryMs = 0
)

// startMinutes are the watering times the zones begin with.
var startMinutes = []int64{20, 10, 30}

type addReq struct {
	ID      int64
	Minutes int64
}

type setReq struct {
	ID      int64
	Minutes int64
}

type reply struct{ ID int64 }

// controller holds one zone's watering time and makes each change it is asked for.
type controller struct {
	net  Net
	mark Marker
	name string
	zone *Zone
}

func (c *controller) Receive(from string, msg any) {
	switch m := msg.(type) {
	case addReq:
		c.zone.Value += m.Minutes
		c.applied(from, m.ID)
	case setReq:
		c.zone.Value = m.Minutes
		c.applied(from, m.ID)
	}
}

func (c *controller) applied(to string, id int64) {
	c.zone.Applied++
	c.mark.Mark(c.name, "applied")
	c.net.Send(c.name, to, reply{ID: id})
}

// attempt is the phone's work on one zone: the request it keeps resending until an answer comes.
type attempt struct {
	zone  *Zone
	id    int64
	tries int
}

// app is the phone: it sends one request per zone and resends each until it is answered or out of tries.
type app struct {
	net      Net
	clock    Clock
	mark     Marker
	cfg      Config
	out      *Outcome
	attempts []*attempt
}

func (a *app) request(t *attempt) any {
	if a.cfg.Absolute {
		return setReq{ID: t.id, Minutes: t.zone.Target}
	}
	return addReq{ID: t.id, Minutes: stepMin}
}

func (a *app) send(t *attempt) {
	t.tries++
	if t.tries == 1 {
		a.mark.Mark(phone, "request")
	} else {
		a.mark.Mark(phone, "retry")
	}
	a.net.Send(phone, t.zone.Name, a.request(t))
	a.clock.After(phone, retryMs, func() { a.check(t) })
}

// check resends the request when the zone has not answered, or gives up after maxTries sends.
func (a *app) check(t *attempt) {
	if t.zone.Acked || t.zone.GaveUp {
		return
	}
	if t.tries >= maxTries {
		t.zone.GaveUp = true
		a.finish()
		return
	}
	a.send(t)
}

func (a *app) finish() { a.out.DoneAt = a.clock.Now() }

func (a *app) Receive(from string, msg any) {
	r, ok := msg.(reply)
	if !ok {
		return
	}
	for _, t := range a.attempts {
		if t.zone.Name == from && t.id == r.ID && !t.zone.Acked {
			t.zone.Acked = true
			a.mark.Mark(phone, "answered")
			a.finish()
		}
	}
}

// Run registers the zones and the phone and has the phone send its first requests at time 0. The result
// fills in while the caller runs the clock.
func Run(net Net, clock Clock, mark Marker, cfg Config) *Outcome {
	out := &Outcome{Zones: make([]Zone, len(startMinutes))}
	a := &app{net: net, clock: clock, mark: mark, cfg: cfg, out: out}
	for i, minutes := range startMinutes {
		z := &out.Zones[i]
		*z = Zone{Name: "zone-" + strconv.Itoa(i+1), Before: minutes, Target: minutes + stepMin, Value: minutes}
		net.AddNode(z.Name, &controller{net: net, mark: mark, name: z.Name, zone: z})
		a.attempts = append(a.attempts, &attempt{zone: z, id: int64(i + 1)})
	}
	net.AddNode(phone, a)
	for _, t := range a.attempts {
		clock.After(phone, firstTryMs, func() { a.send(t) })
	}
	return out
}

// Simulate runs one config in a simulated world with the given faults.
func Simulate(seed uint64, cfg Config, faults []sim.Fault, until, maxEvents int64) (*Outcome, *sim.World) {
	w := sim.NewWorld(seed, sim.Options{Faults: faults, MaxEvents: maxEvents})
	out := Run(w, w, w.Log, cfg)
	w.Run(until)
	return out, w
}
