package sim

import (
	"slices"
	"testing"
)

type stamper struct {
	w     *World
	times []int64
	on    func()
}

func (s *stamper) Receive(_ string, msg any) {
	s.times[msg.(int)] = s.w.Now()
	if s.on != nil {
		s.on()
	}
}

func deliveriesBySend(faults []Fault, n int) []int64 {
	w := NewWorld(21, Options{Faults: faults})
	s := &stamper{w: w, times: make([]int64, n)}
	for i := range s.times {
		s.times[i] = -1
	}
	w.AddNode("b", s)
	for i := 0; i < n; i++ {
		w.After("a", int64(i*5), func() { w.Send("a", "b", i) })
	}
	w.Run(10000)
	return s.times
}

func TestPartitionDoesNotShiftOtherDeliveryTimes(t *testing.T) {
	plain := deliveriesBySend(nil, 30)
	cut := deliveriesBySend([]Fault{Partition("a", "b", 40, 90), Drop("a", "b", 100, 120, 500)}, 30)
	inside := 0
	for i := range plain {
		sendAt := int64(i * 5)
		if (sendAt >= 40 && sendAt < 90) || (sendAt >= 100 && sendAt < 120) {
			inside++
			continue
		}
		if plain[i] != cut[i] {
			t.Fatalf("send %d: delivered at %d without faults, %d with", i, plain[i], cut[i])
		}
	}
	if inside == 0 {
		t.Fatal("no send fell inside a window")
	}
}

func TestRunAdvancesTheClockToUntil(t *testing.T) {
	w := NewWorld(1, Options{})
	w.After("n", 10, func() {})
	w.Run(50)
	if w.Now() != 50 || w.Metrics.Get("virtual_ms") != 50 {
		t.Fatalf("now=%d virtual_ms=%d", w.Now(), w.Metrics.Get("virtual_ms"))
	}
}

func TestInvalidDelayRangesPanicNamingLoAndHi(t *testing.T) {
	for _, c := range []struct {
		name string
		fn   func()
	}{
		{"world reversed", func() { NewWorld(1, Options{DelayLo: 9, DelayHi: 3}) }},
		{"world negative", func() { NewWorld(1, Options{DelayLo: -1, DelayHi: 3}) }},
		{"fault reversed", func() { Delay("a", "b", 0, 1, 9, 3) }},
		{"fault negative", func() { Delay("a", "b", 0, 1, -2, 3) }},
	} {
		func() {
			defer func() {
				msg, _ := recover().(string)
				if msg == "" || !contains(msg, "lo") || !contains(msg, "hi") {
					t.Errorf("%s: panic message %q", c.name, msg)
				}
			}()
			c.fn()
		}()
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestSkewFaultsOnOneNodeSum(t *testing.T) {
	w := NewWorld(1, Options{Faults: []Fault{Skew("a", 100), Skew("a", -30), Skew("b", 7)}})
	if w.NodeNow("a") != 70 || w.NodeNow("b") != 7 {
		t.Fatalf("a=%d b=%d", w.NodeNow("a"), w.NodeNow("b"))
	}
}

func TestPausedItemsKeepOriginalOrderAheadOfItemsDueAtTheEnd(t *testing.T) {
	w := NewWorld(1, Options{Faults: []Fault{Pause("b", 10, 50)}})
	var order []string
	w.After("b", 50, func() { order = append(order, "C") }) // first due at t1, scheduled first
	w.After("b", 12, func() { order = append(order, "A") })
	w.After("b", 45, func() { order = append(order, "B") })
	w.Run(100)
	if !slices.Equal(order, []string{"A", "B", "C"}) {
		t.Fatalf("order %v", order)
	}
}
