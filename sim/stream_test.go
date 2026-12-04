package sim

import (
	"slices"
	"testing"
)

// deliveryTimes records, per send, when it arrived. With extraDraws, the handlers draw from a
// separate workload stream at different times.
func deliveryTimes(extraDraws bool) []int64 {
	w := NewWorld(9, Options{})
	s := &stamper{w: w, times: make([]int64, 20)}
	w.AddNode("b", s)
	if extraDraws {
		s.on = func() { w.Stream("workload").Below(1000) }
	}
	for i := 0; i < 20; i++ {
		w.After("a", int64(i*3), func() {
			if extraDraws && i%2 == 0 {
				w.Stream("workload").Below(1000)
			}
			w.Send("a", "b", i)
		})
	}
	w.Run(1000)
	return s.times
}

func TestNewStreamDoesNotShiftNetDelay(t *testing.T) {
	a, b := deliveryTimes(false), deliveryTimes(true)
	if !slices.Equal(a, b) {
		t.Fatalf("a=%v b=%v", a, b)
	}
	for i, at := range a {
		if at <= int64(i*3) {
			t.Fatalf("send %d never delivered: %v", i, a)
		}
	}
}

func TestSortedKeysAndMetricNames(t *testing.T) {
	m := &Metrics{}
	m.Add("b", 1)
	m.Add("a", 2)
	m.Add("b", 1)
	if !slices.Equal(m.Names(), []string{"a", "b"}) || m.Get("b") != 2 || m.Get("zzz") != 0 {
		t.Fatalf("names %v", m.Names())
	}
}
