package sim

// Handler receives messages for a node.
type Handler interface {
	Receive(from string, msg any)
}

// Restarter is implemented by handlers that reload their state after a crash ends.
type Restarter interface {
	Restart()
}

type node struct {
	h     Handler
	downs int   // active crash causes; the node is down while any remain
	epoch int64 // bumped at a crash; timers from an older epoch never fire
	skew  int64
}

func (w *World) node(name string) *node {
	n, ok := w.nodes[name]
	if !ok {
		n = &node{}
		w.nodes[name] = n
	}
	return n
}

// AddNode registers the handler that receives messages for name.
func (w *World) AddNode(name string, h Handler) { w.node(name).h = h }

// NodeNow is the virtual time as the node reads it, including its skew.
func (w *World) NodeNow(name string) int64 { return w.now + w.node(name).skew }

// After runs fn on the node's behalf after ms virtual milliseconds, unless the node crashes first.
func (w *World) After(name string, ms int64, fn func()) {
	n := w.node(name)
	if n.downs > 0 {
		return
	}
	ms = max(ms, 0)
	ep := n.epoch
	w.q.push(w.now+ms, func() { w.fire(name, n, ep, fn) })
}

func (w *World) fire(name string, n *node, ep int64, fn func()) {
	if n.epoch != ep {
		return
	}
	if end, ok := w.pauseEnd(name); ok {
		w.q.pushDeferred(end, w.cur, func() { w.fire(name, n, ep, fn) })
		return
	}
	w.Log.add(KindTimer, name, "", "", "")
	fn()
}

// addCrashCause records one more reason for the node to be down; the first one crashes it.
func (w *World) addCrashCause(name string) {
	n := w.node(name)
	n.downs++
	if n.downs > 1 {
		return
	}
	n.epoch++
	w.Log.add(KindCrash, name, "", "", "")
	if d, ok := w.disks[name]; ok {
		d.crash()
	}
}

// removeCrashCause ends one reason; the node restarts when none remain.
func (w *World) removeCrashCause(name string) {
	n := w.node(name)
	if n.downs == 0 {
		return
	}
	n.downs--
	if n.downs > 0 {
		return
	}
	w.Log.add(KindRestart, name, "", "", "")
	if r, ok := n.h.(Restarter); ok {
		r.Restart()
	}
}
