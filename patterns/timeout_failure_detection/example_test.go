package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously and records what was sent.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
	sent     []string
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.sent = append(n.sent, from+">"+to)
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

type timer struct {
	at int64
	fn func()
}

// fakeClock fires timers in time order when told to.
type fakeClock struct {
	now    int64
	timers []timer
}

func (c *fakeClock) Now() int64 { return c.now }

func (c *fakeClock) After(_ string, ms int64, fn func()) {
	c.timers = append(c.timers, timer{c.now + ms, fn})
}

func (c *fakeClock) runUntil(t int64) {
	for {
		slices.SortStableFunc(c.timers, func(a, b timer) int { return int(a.at - b.at) })
		if len(c.timers) == 0 || c.timers[0].at > t {
			c.now = max(c.now, t)
			return
		}
		next := c.timers[0]
		c.timers = c.timers[1:]
		c.now = next.at
		next.fn()
	}
}

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

// fixture builds the detector without starting the taxi, so a test decides when each message arrives.
type fixture struct {
	out   *Outcome
	clock *fakeClock
	mark  *fakeMarker
	mon   *monitor
}

func newFixture(cfg Config) *fixture {
	clock, mark, out := &fakeClock{}, &fakeMarker{}, &Outcome{}
	return &fixture{out: out, clock: clock, mark: mark, mon: &monitor{cfg: cfg, clock: clock, mark: mark, out: out}}
}

// beatAt delivers one message at time t, firing any timer due first.
func (f *fixture) beatAt(t int64) {
	f.clock.runUntil(t)
	f.mon.Receive(taxi, beat{})
}

func TestFixedTimeoutSuspectsWhenTheNextMessageIsLate(t *testing.T) {
	f := newFixture(Config{FixedMs: 150})
	f.beatAt(0)
	f.clock.runUntil(149)
	if len(f.out.Suspicions) != 0 {
		t.Fatalf("suspected at %v before the timeout ran out", f.out.Suspicions)
	}
	f.clock.runUntil(150)
	if !slices.Equal(f.out.Suspicions, []int64{150}) || !f.out.SuspectedEnd {
		t.Fatalf("got %+v, want one suspicion at 150", *f.out)
	}
}

func TestAMessageResetsTheTimer(t *testing.T) {
	f := newFixture(Config{FixedMs: 150})
	for at := int64(0); at <= 500; at += 100 {
		f.beatAt(at)
	}
	f.clock.runUntil(649)
	if len(f.out.Suspicions) != 0 || f.out.SuspectedEnd {
		t.Fatalf("suspected a taxi that kept sending: %+v", *f.out)
	}
}

func TestALateMessageTakesTheSuspicionBack(t *testing.T) {
	f := newFixture(Config{FixedMs: 150})
	f.beatAt(0)
	f.beatAt(300)
	if f.out.Recants != 1 || f.out.SuspectedEnd {
		t.Fatalf("got %+v, want the suspicion taken back", *f.out)
	}
	if !slices.Equal(f.mark.tags, []string{"dispatcher:beat", "dispatcher:suspect", "dispatcher:recant"}) {
		t.Fatalf("marks %v", f.mark.tags)
	}
}

func TestAdaptiveWaitsTheBootstrapUntilItHasEnoughGaps(t *testing.T) {
	f := newFixture(Config{Adaptive: true})
	for i := int64(0); i < minSamples; i++ { // minSamples messages give minSamples-1 gaps
		f.beatAt(i * 100)
	}
	if got := f.mon.timeout(); got != bootstrapMs {
		t.Fatalf("timeout %d with %d gaps, want the bootstrap %d", got, len(f.mon.gaps), bootstrapMs)
	}
	f.beatAt(minSamples * 100)
	if got := f.mon.timeout(); got != 100 {
		t.Fatalf("timeout %d for gaps that never vary, want the mean 100", got)
	}
}

func TestAdaptiveTimeoutIsMeanPlusDeviations(t *testing.T) {
	m := &monitor{cfg: Config{Adaptive: true}, gaps: []int64{60, 140, 60, 140, 60, 140, 60, 140}}
	if got, want := m.timeout(), int64(100+deviations*40); got != want {
		t.Fatalf("timeout %d, want %d", got, want)
	}
}

func TestAdaptiveTimeoutOnlyLooksAtTheLastGaps(t *testing.T) {
	f := newFixture(Config{Adaptive: true})
	at := int64(0)
	for i := 0; i < 3*windowGaps; i++ {
		f.beatAt(at)
		at += 100
	}
	if len(f.mon.gaps) != windowGaps {
		t.Fatalf("kept %d gaps, want %d", len(f.mon.gaps), windowGaps)
	}
}

func TestMeanAndMeanDeviation(t *testing.T) {
	cases := []struct {
		values        []int64
		mean, average int64
	}{
		{[]int64{100, 100, 100}, 100, 0},
		{[]int64{60, 140}, 100, 40},
		{[]int64{90, 100, 140}, 110, 20}, // distances 20, 10 and 30
	}
	for _, c := range cases {
		if meanOf(c.values) != c.mean || meanDeviation(c.values) != c.average {
			t.Errorf("%v: mean %d deviation %d", c.values, meanOf(c.values), meanDeviation(c.values))
		}
	}
}

func TestSenderSendsEveryIntervalToTheDispatcher(t *testing.T) {
	n, c, m := &fakeNet{}, &fakeClock{}, &fakeMarker{}
	Run(n, c, m, Config{FixedMs: 150})
	c.runUntil(350)
	if !slices.Equal(n.sent, []string{"taxi>dispatcher", "taxi>dispatcher", "taxi>dispatcher", "taxi>dispatcher"}) {
		t.Fatalf("sent %v", n.sent)
	}
}

func TestFalseSuspicionsAndDetectionTime(t *testing.T) {
	o := Outcome{Suspicions: []int64{500, 900, 3150}, SuspectedEnd: true}
	if got := FalseSuspicions(o, 3000); got != 2 {
		t.Fatalf("false suspicions %d, want 2", got)
	}
	if after, ok := DetectedAfter(o, 3000); !ok || after != 150 {
		t.Fatalf("detected after %d, %v", after, ok)
	}
	if _, ok := DetectedAfter(Outcome{Suspicions: []int64{500}}, 3000); ok {
		t.Fatal("a dispatcher that ends trusting the taxi counted as detecting")
	}
}

func TestSimulatedWorldFixedTimeoutRaisesFalseSuspicionsAdaptiveDoesNot(t *testing.T) {
	fixed, _ := Simulate(exampleScenario, Config{FixedMs: 150}, 0)
	adaptive, _ := Simulate(exampleScenario, Config{Adaptive: true}, 0)
	died := exampleScenario.DiedAtMs
	if FalseSuspicions(*fixed, died) == 0 {
		t.Fatalf("fixed timeout never suspected a live taxi: %+v", *fixed)
	}
	if got := FalseSuspicions(*adaptive, died); got != 0 {
		t.Fatalf("adaptive timeout suspected a live taxi %d times: %+v", got, *adaptive)
	}
	fa, _ := DetectedAfter(*fixed, died)
	aa, ok := DetectedAfter(*adaptive, died)
	if !ok || aa <= fa {
		t.Fatalf("adaptive detected after %d, fixed after %d: the adaptive timeout should be slower here", aa, fa)
	}
}
