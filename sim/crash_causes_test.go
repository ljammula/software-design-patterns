package sim

import (
	"slices"
	"testing"
)

func restartTimes(w *World) []int64 {
	var out []int64
	for _, e := range kinds(w.Log, KindRestart) {
		out = append(out, e.At)
	}
	return out
}

func TestOverlappingCrashWindowsRestartOnceAtTheLastEnd(t *testing.T) {
	w, recs := newWorld(t, Options{Faults: []Fault{Crash("n", 10, 30), Crash("n", 20, 40)}}, "n")
	w.Run(100)
	if got := restartTimes(w); !slices.Equal(got, []int64{40}) || recs["n"].restarts != 1 {
		t.Fatalf("restarts at %v, Restart() calls %d", got, recs["n"].restarts)
	}
}

func TestBackToBackCrashWindowsKeepNodeDownInEitherListOrder(t *testing.T) {
	for _, fs := range [][]Fault{
		{Crash("n", 20, 30), Crash("n", 10, 20)},
		{Crash("n", 10, 20), Crash("n", 20, 30)},
	} {
		w, recs := newWorld(t, Options{Faults: fs}, "n")
		w.Run(100)
		if got := restartTimes(w); !slices.Equal(got, []int64{30}) || recs["n"].restarts != 1 {
			t.Fatalf("faults %v: restarts at %v", fs, got)
		}
		if c := kinds(w.Log, KindCrash); len(c) != 1 {
			t.Fatalf("crash events %v", c)
		}
	}
}

func TestCrashAfterInsideACrashWindowEndsWithTheWindow(t *testing.T) {
	w, _ := newWorld(t, Options{Faults: []Fault{CrashAfter("n", 0), Crash("n", 10, 20)}}, "n")
	d := w.Disk("n")
	w.After("n", 9, func() {
		if err := d.Write(1, []byte("x")); err != ErrCrashed {
			t.Errorf("write err = %v", err)
		}
	})
	w.Run(100)
	if got := restartTimes(w); !slices.Equal(got, []int64{20}) {
		t.Fatalf("restarts at %v, want [20]", got)
	}
}

type onRestart struct{ fn func() }

func (onRestart) Receive(string, any) {}
func (r onRestart) Restart()          { r.fn() }

func TestEachCrashAfterFiresOnceIndependently(t *testing.T) {
	w := NewWorld(1, Options{Faults: []Fault{CrashAfter("n", 3), CrashAfter("n", 10)}})
	d := w.Disk("n")
	bursts := 0
	var burst func()
	burst = func() {
		bursts++
		for i := 0; i < 8; i++ {
			_ = d.Write(int64(i), []byte("x"))
		}
	}
	// Timers die with a crash, so each restart schedules the next burst.
	w.AddNode("n", onRestart{fn: func() {
		if bursts < 5 {
			w.After("n", 5, burst)
		}
	}})
	w.After("n", 1, burst) // 3 ops succeed, the 4th crashes
	w.Run(100)
	// Burst 2 gets ops 4..10, so its 8th write is op 11 and fires the second fault; a third burst would restart nothing.
	if got := len(kinds(w.Log, KindCrash)); got != 2 || bursts != 3 {
		t.Fatalf("crashes=%d bursts=%d", got, bursts)
	}
}
