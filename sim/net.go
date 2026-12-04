package sim

import "fmt"

// Send sends msg from one node to another through the simulated network. Every send draws one
// delay from net-delay and one roll from net-drop, whatever the faults, so a fault never shifts
// the draws of other messages.
func (w *World) Send(from, to string, msg any) {
	data := fmt.Sprint(msg)
	name := fmt.Sprintf("%T", msg)
	w.Metrics.Add("messages", 1)
	w.Metrics.Add("bytes_sent", int64(len(data)))
	w.Log.add(KindSend, from, to, name, data)
	lo, hi := w.delayRange(from, to)
	at := w.now + w.Stream("net-delay").Between(lo, hi)
	roll := w.Stream("net-drop").Below(1000)
	if reason := w.dropReason(from, to, roll); reason != "" {
		w.dropped(from, to, reason, data)
		return
	}
	w.q.push(at, func() { w.deliver(from, to, name, msg, data) })
}

func (w *World) dropped(from, to, reason, data string) {
	w.Metrics.Add("messages_dropped", 1)
	w.Log.add(KindDrop, from, to, reason, data)
}

// dropReason checks, in fixed order: sender down, partition, drop fault.
func (w *World) dropReason(from, to string, roll int64) string {
	if w.node(from).downs > 0 {
		return "crashed"
	}
	for _, f := range w.opts.Faults {
		if f.Kind == FaultPartition && f.activeAt(w.now) && (f.onLink(from, to) || f.onLink(to, from)) {
			return "partition"
		}
	}
	if roll < w.dropP(from, to) {
		return FaultDrop
	}
	return ""
}

func (w *World) delayRange(from, to string) (int64, int64) {
	for _, f := range w.opts.Faults {
		if f.Kind == FaultDelay && f.activeAt(w.now) && f.onLink(from, to) {
			return f.Lo, f.Hi
		}
	}
	return w.opts.DelayLo, w.opts.DelayHi
}

func (w *World) deliver(from, to, name string, msg any, data string) {
	n := w.node(to)
	if n.downs > 0 {
		w.dropped(from, to, "crashed", data)
		return
	}
	if end, ok := w.pauseEnd(to); ok {
		w.q.pushDeferred(end, w.cur, func() { w.deliver(from, to, name, msg, data) })
		return
	}
	w.Log.add(KindDeliver, from, to, name, data)
	if n.h != nil {
		n.h.Receive(from, msg)
	}
}

// dropP is the highest P among active drop faults on the link, 0 when none.
func (w *World) dropP(from, to string) int64 {
	p := int64(0)
	for _, f := range w.opts.Faults {
		if f.Kind == FaultDrop && f.activeAt(w.now) && f.onLink(from, to) {
			p = max(p, f.P)
		}
	}
	return p
}
