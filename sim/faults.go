package sim

import "fmt"

// Fault kinds.
const (
	FaultPartition  = "partition"
	FaultDelay      = "delay"
	FaultDrop       = "drop"
	FaultCrash      = "crash"
	FaultPause      = "pause"
	FaultSkew       = "skew"
	FaultCrashAfter = "crash_after"
)

const anyNode = "*"

// crashAfterRestartMs is how long a CrashAfter crash lasts on its own.
const crashAfterRestartMs = 1

// Fault is one scheduled failure. Links are directed A -> B; "*" matches any node.
type Fault struct {
	Kind   string
	A, B   string
	T0, T1 int64
	P      int64 // drop: per thousand
	Lo, Hi int64 // delay range; skew uses Lo as the offset
	N      int64 // crash_after: disk ops that succeed first
}

// Partition cuts both directions between a and b during [t0, t1).
func Partition(a, b string, t0, t1 int64) Fault {
	return Fault{Kind: FaultPartition, A: a, B: b, T0: t0, T1: t1}
}

// Drop loses messages a -> b with probability perThousand/1000 during [t0, t1). When several
// active drop faults match a link, the highest P applies (one roll per send).
func Drop(a, b string, t0, t1, perThousand int64) Fault {
	return Fault{Kind: FaultDrop, A: a, B: b, T0: t0, T1: t1, P: perThousand}
}

// Delay replaces the delay range of messages a -> b during [t0, t1).
func Delay(a, b string, t0, t1, lo, hi int64) Fault {
	if lo < 0 || lo > hi {
		panic(badRange(lo, hi))
	}
	return Fault{Kind: FaultDelay, A: a, B: b, T0: t0, T1: t1, Lo: lo, Hi: hi}
}

// Crash takes node down during [t0, t1) and restarts it at t1.
func Crash(node string, t0, t1 int64) Fault {
	return Fault{Kind: FaultCrash, A: node, T0: t0, T1: t1}
}

// Pause stops node from running during [t0, t1) without losing its state.
func Pause(node string, t0, t1 int64) Fault {
	return Fault{Kind: FaultPause, A: node, T0: t0, T1: t1}
}

// Skew makes node's clock read ms ahead from the start.
func Skew(node string, ms int64) Fault {
	return Fault{Kind: FaultSkew, A: node, Lo: ms}
}

// CrashAfter crashes node at its disk operation number nDiskOps+1, counted over the node's whole
// life. Each CrashAfter fault fires at most once. The crash ends crashAfterRestartMs later, or
// when the last overlapping Crash window ends.
func CrashAfter(node string, nDiskOps int64) Fault {
	return Fault{Kind: FaultCrashAfter, A: node, N: nDiskOps}
}

func (f Fault) windowed() bool {
	switch f.Kind {
	case FaultPartition, FaultDrop, FaultDelay, FaultCrash, FaultPause:
		return true
	}
	return false
}

func (f Fault) activeAt(t int64) bool { return f.T0 <= t && t < f.T1 }

func (f Fault) onLink(from, to string) bool {
	return (f.A == anyNode || f.A == from) && (f.B == anyNode || f.B == to)
}

// pauseEnd reports when the node's active pause ends, if it is paused now.
func (w *World) pauseEnd(name string) (int64, bool) {
	end, paused := int64(0), false
	for _, f := range w.opts.Faults {
		if f.Kind == FaultPause && f.A == name && f.activeAt(w.now) {
			end, paused = max(end, f.T1), true
		}
	}
	return end, paused
}

// scheduleFaults queues the start and end events of windowed faults and applies skews.
func (w *World) scheduleFaults() {
	for _, f := range w.opts.Faults {
		f.validate()
	}
	for _, f := range w.opts.Faults {
		if f.Kind == FaultSkew {
			w.node(f.A).skew += f.Lo
		}
		if f.windowed() {
			w.q.push(f.T0, func() { w.startFault(f) })
		}
	}
	// Ends are queued after every start, so back-to-back windows overlap at the boundary.
	for _, f := range w.opts.Faults {
		if f.windowed() {
			w.q.push(f.T1, func() { w.endFault(f) })
		}
	}
}

func (w *World) startFault(f Fault) {
	w.Log.add(KindFaultStart, f.A, f.B, f.Kind, "")
	if f.Kind == FaultCrash {
		w.addCrashCause(f.A)
	}
}

func (w *World) endFault(f Fault) {
	w.Log.add(KindFaultEnd, f.A, f.B, f.Kind, "")
	if f.Kind == FaultCrash {
		w.removeCrashCause(f.A)
	}
}

// validate panics when a fault is malformed, whichever way it was built.
func (f Fault) validate() {
	bad := func(why string) { panic(fmt.Sprintf("sim: invalid %s fault %+v: %s", f.Kind, f, why)) }
	if f.windowed() && f.T0 > f.T1 {
		bad("needs t0 <= t1")
	}
	switch {
	case f.Kind == FaultDrop && (f.P < 0 || f.P > 1000):
		bad("needs 0 <= P <= 1000")
	case f.Kind == FaultDelay && (f.Lo < 0 || f.Lo > f.Hi):
		bad("needs 0 <= lo <= hi")
	case f.Kind == FaultCrashAfter && f.N < 0:
		bad("needs N >= 0")
	}
}
