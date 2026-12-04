package sim

import (
	"strings"
	"testing"
)

func panics(fn func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg, _ = r.(string)
			if msg == "" {
				msg = "non-string panic"
			}
		}
	}()
	fn()
	return ""
}

func TestNewWorldRejectsInvalidFaults(t *testing.T) {
	for _, c := range []struct {
		name string
		f    Fault
	}{
		{"partition", Partition("a", "b", 5, 1)},
		{"crash", Crash("n", 9, 3)},
		{"pause", Pause("n", 9, 3)},
		{"drop", Fault{Kind: FaultDrop, A: "a", B: "b", T0: 0, T1: 1, P: 1001}},
		{"drop", Fault{Kind: FaultDrop, A: "a", B: "b", T0: 0, T1: 1, P: -1}},
		{"delay", Fault{Kind: FaultDelay, A: "a", B: "b", T0: 0, T1: 1, Lo: 5, Hi: 2}},
		{"delay", Fault{Kind: FaultDelay, A: "a", B: "b", T0: 0, T1: 1, Lo: -1, Hi: 2}},
		{"crash_after", CrashAfter("n", -1)},
	} {
		msg := panics(func() { NewWorld(1, Options{Faults: []Fault{c.f}}) })
		if !strings.Contains(msg, c.name) {
			t.Errorf("%+v: panic message %q does not name the fault", c.f, msg)
		}
	}
	if msg := panics(func() { NewWorld(1, Options{Faults: []Fault{Drop("a", "b", 0, 1, 1000), Crash("n", 3, 3)}}) }); msg != "" {
		t.Errorf("valid faults rejected: %s", msg)
	}
}

func TestOverlappingDropFaultsUseTheHighestP(t *testing.T) {
	w, _ := newWorld(t, Options{Faults: []Fault{Drop("a", "b", 0, 1000, 0), Drop("a", "*", 0, 1000, 1000)}}, "a", "b")
	for i := 0; i < 20; i++ {
		sendAt(w, int64(i), "a", "b", i)
	}
	w.Run(1000)
	if got := w.Metrics.Get("messages_dropped"); got != 20 {
		t.Fatalf("dropped %d of 20", got)
	}
}

func TestRunRejectsUntilBeyondTheGuard(t *testing.T) {
	w := NewWorld(1, Options{})
	w.Run(maxRunUntil)
	if msg := panics(func() { w.Run(maxRunUntil + 1) }); !strings.Contains(msg, "until") {
		t.Fatalf("panic message %q", msg)
	}
}

func TestCrashAfterRestartsAfterTheNamedDelay(t *testing.T) {
	w, _ := newWorld(t, Options{Faults: []Fault{CrashAfter("n", 0)}}, "n")
	w.After("n", 4, func() { _ = w.Disk("n").Write(1, nil) })
	w.Run(100)
	if got := restartTimes(w); len(got) != 1 || got[0] != 4+crashAfterRestartMs {
		t.Fatalf("restarts at %v", got)
	}
}
