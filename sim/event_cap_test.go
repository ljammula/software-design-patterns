package sim

import "testing"

// pinger schedules a follow-up event forever, so only the cap ends the run.
func pingForever(w *World) {
	var tick func()
	tick = func() { w.After("n", 1, tick) }
	w.After("n", 0, tick)
}

func TestRunStopsAtTheEventCap(t *testing.T) {
	w := NewWorld(1, Options{MaxEvents: 50})
	pingForever(w)
	w.Run(1000)
	if !w.Overflow() || w.Processed() != 50 {
		t.Fatalf("overflow %v processed %d", w.Overflow(), w.Processed())
	}
}

func TestRunBelowTheCapDoesNotOverflow(t *testing.T) {
	w := NewWorld(1, Options{MaxEvents: 5000})
	pingForever(w)
	w.Run(100)
	if w.Overflow() || w.Processed() == 0 || w.Processed() > 5000 {
		t.Fatalf("overflow %v processed %d", w.Overflow(), w.Processed())
	}
}

func TestDefaultCapIsTwoHundredThousand(t *testing.T) {
	w := NewWorld(1, Options{})
	pingForever(w)
	w.Run(1 << 30)
	if !w.Overflow() || w.Processed() != 200000 {
		t.Fatalf("overflow %v processed %d", w.Overflow(), w.Processed())
	}
}

func TestExactlyCapEventsIsNotAnOverflow(t *testing.T) {
	w := NewWorld(1, Options{MaxEvents: 3})
	for i := 0; i < 3; i++ {
		w.After("n", int64(i), func() {})
	}
	w.Run(100)
	if w.Overflow() || w.Processed() != 3 {
		t.Fatalf("overflow %v processed %d", w.Overflow(), w.Processed())
	}
}
