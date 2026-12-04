package sim

import (
	"slices"
	"testing"
)

func TestEqualTimesRunInScheduleOrder(t *testing.T) {
	w := NewWorld(1, Options{})
	var order []int
	for i := 0; i < 5; i++ {
		w.After("n", 10, func() { order = append(order, i) })
	}
	w.Run(100)
	if !slices.Equal(order, []int{0, 1, 2, 3, 4}) {
		t.Fatalf("order = %v", order)
	}
}

func TestRunStopsBeforeLaterEvents(t *testing.T) {
	w := NewWorld(1, Options{})
	ran := 0
	w.After("n", 10, func() { ran++ })
	w.After("n", 11, func() { ran++ })
	w.Run(10)
	if ran != 1 || w.Now() != 10 || w.Metrics.Get("virtual_ms") != 10 {
		t.Fatalf("ran=%d now=%d", ran, w.Now())
	}
	w.Run(11)
	if ran != 2 {
		t.Fatalf("ran=%d after second run", ran)
	}
}
