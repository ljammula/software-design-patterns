package sim

import "testing"

func sendAt(w *World, at int64, from, to string, msg any) {
	w.After(from, at, func() { w.Send(from, to, msg) })
}

func TestPartitionDropsBothWaysInsideWindowOnly(t *testing.T) {
	w, recs := newWorld(t, Options{Faults: []Fault{Partition("a", "b", 10, 20)}}, "a", "b")
	for _, at := range []int64{5, 12, 25} {
		sendAt(w, at, "a", "b", at)
		sendAt(w, at, "b", "a", at)
	}
	w.Run(100)
	if got := w.Metrics.Get("messages_dropped"); got != 2 {
		t.Fatalf("dropped = %d, want 2", got)
	}
	if len(recs["a"].got) != 2 || len(recs["b"].got) != 2 {
		t.Fatalf("a=%v b=%v", recs["a"].got, recs["b"].got)
	}
	if n := len(kinds(w.Log, KindFaultStart)) + len(kinds(w.Log, KindFaultEnd)); n != 2 {
		t.Fatalf("fault events = %d", n)
	}
}

func TestDropFaultExtremes(t *testing.T) {
	for _, tc := range []struct{ p, dropped int64 }{{1000, 20}, {0, 0}} {
		w, _ := newWorld(t, Options{Faults: []Fault{Drop("a", "b", 0, 1000, tc.p)}}, "a", "b")
		for i := 0; i < 20; i++ {
			sendAt(w, int64(i), "a", "b", i)
		}
		w.Run(1000)
		if got := w.Metrics.Get("messages_dropped"); got != tc.dropped {
			t.Fatalf("P=%d dropped %d, want %d", tc.p, got, tc.dropped)
		}
	}
}

func TestDelayWindowChangesDeliveryTime(t *testing.T) {
	w, recs := newWorld(t, Options{Faults: []Fault{Delay("a", "b", 10, 20, 100, 100)}}, "a", "b")
	sendAt(w, 0, "a", "b", "early")
	sendAt(w, 12, "a", "b", "slow")
	w.Run(1000)
	got := recs["b"].got
	if len(got) != 2 || got[1] != "112:a:slow" {
		t.Fatalf("got %v", got)
	}
}

func TestCrashDropsDeliveriesCancelsTimersAndRestarts(t *testing.T) {
	w, recs := newWorld(t, Options{DelayLo: 5, DelayHi: 5, Faults: []Fault{Crash("b", 10, 30)}}, "a", "b")
	fired := 0
	w.After("b", 15, func() { fired++ })
	w.After("b", 40, func() { fired += 10 })       // set before the crash: cancelled too
	sendAt(w, 8, "a", "b", "arrives-during-crash") // delivered at 13, node down
	sendAt(w, 35, "a", "b", "after")
	w.Run(100)
	if fired != 0 {
		t.Fatalf("timers fired: %d", fired)
	}
	if recs["b"].restarts != 1 {
		t.Fatalf("restarts = %d", recs["b"].restarts)
	}
	if got := recs["b"].got; len(got) != 1 || got[0] != "40:a:after" {
		t.Fatalf("got %v", got)
	}
	if d := kinds(w.Log, KindDrop); len(d) != 1 || d[0].Name != "crashed" {
		t.Fatalf("drops %v", d)
	}
	if r := kinds(w.Log, KindRestart); len(r) != 1 || r[0].At != 30 {
		t.Fatalf("restart events %v", r)
	}
}

func TestPauseDefersDeliveryAndTimerInOrderKeepingState(t *testing.T) {
	w, recs := newWorld(t, Options{DelayLo: 5, DelayHi: 5, Faults: []Fault{Pause("b", 10, 50)}}, "a", "b")
	var order []string
	w.After("b", 20, func() { order = append(order, "timer@"+itoa(w.Now())) })
	sendAt(w, 12, "a", "b", "m") // due at 17, before the timer at 20
	w.Run(100)
	if got := recs["b"].got; len(got) != 1 || got[0] != "50:a:m" {
		t.Fatalf("got %v", got)
	}
	if len(order) != 1 || order[0] != "timer@50" {
		t.Fatalf("order %v", order)
	}
	ev := w.Log.Events()
	var seq []string
	for _, e := range ev {
		if e.At == 50 && (e.Kind == KindDeliver || e.Kind == KindTimer) {
			seq = append(seq, e.Kind)
		}
	}
	if len(seq) != 2 || seq[0] != KindDeliver || seq[1] != KindTimer {
		t.Fatalf("order at 50: %v", seq)
	}
	if recs["b"].restarts != 0 {
		t.Fatal("pause must not restart")
	}
}

func TestSkewShiftsOnlyThatNode(t *testing.T) {
	w := NewWorld(1, Options{Faults: []Fault{Skew("a", 250)}})
	w.After("a", 10, func() {})
	w.Run(10)
	if w.NodeNow("a") != 260 || w.NodeNow("b") != 10 || w.Now() != 10 {
		t.Fatalf("a=%d b=%d now=%d", w.NodeNow("a"), w.NodeNow("b"), w.Now())
	}
}

func TestCrashAfterStopsExactlyTheNextOp(t *testing.T) {
	w, recs := newWorld(t, Options{Faults: []Fault{CrashAfter("a", 2)}}, "a")
	d := w.Disk("a")
	var errs []error
	w.After("a", 1, func() {
		errs = append(errs, d.Write(1, []byte("x")), d.Write(2, []byte("y")), d.Write(3, []byte("z")), d.Sync())
	})
	w.Run(100)
	if errs[0] != nil || errs[1] != nil || errs[2] != ErrCrashed || errs[3] != ErrCrashed {
		t.Fatalf("errs %v", errs)
	}
	if w.Metrics.Get("disk_pages_written") != 2 || w.Metrics.Get("disk_syncs") != 0 {
		t.Fatal("ops after the crash were counted")
	}
	if c := kinds(w.Log, KindCrash); len(c) != 1 || c[0].At != 1 {
		t.Fatalf("crash events %v", c)
	}
	if recs["a"].restarts != 1 {
		t.Fatalf("restarts = %d", recs["a"].restarts)
	}
	if _, _, err := d.Read(1); err != nil {
		t.Fatalf("disk still down after restart: %v", err)
	}
}
