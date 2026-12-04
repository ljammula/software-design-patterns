package sim

import "strings"

// Event kinds written by the harness.
const (
	KindSend       = "send"
	KindDeliver    = "deliver"
	KindDrop       = "drop"
	KindTimer      = "timer"
	KindDisk       = "disk"
	KindFaultStart = "fault-start"
	KindFaultEnd   = "fault-end"
	KindCrash      = "crash"
	KindRestart    = "restart"
	KindResult     = "result"
	KindMark       = "mark"
)

// Event is one line of the run log.
type Event struct {
	At   int64  `json:"at"`
	Kind string `json:"kind"`
	Node string `json:"node"`
	To   string `json:"to,omitempty"`
	Name string `json:"name,omitempty"`
	Data string `json:"data,omitempty"`
}

// Log records what happened, in order.
type Log struct {
	events []Event
	now    func() int64
}

func (l *Log) add(kind, node, to, name, data string) {
	l.events = append(l.events, Event{At: l.now(), Kind: kind, Node: node, To: to, Name: name, Data: data})
}

// Events returns the recorded events.
func (l *Log) Events() []Event { return l.events }

// Mark records a stage boundary tag for node.
func (l *Log) Mark(node, tag string) { l.add(KindMark, node, "", tag, "") }

// Result records a client-visible outcome.
func (l *Log) Result(node, name, data string) { l.add(KindResult, node, "", name, data) }

// Text renders one line per event: at kind node[->to] name data, empty fields omitted.
func (l *Log) Text() string {
	var b strings.Builder
	for _, e := range l.events {
		b.WriteString(e.line())
		b.WriteByte('\n')
	}
	return b.String()
}

func (e Event) line() string {
	who := e.Node
	if e.To != "" {
		who += "->" + e.To
	}
	fields := []string{itoa(e.At), e.Kind}
	for _, f := range []string{who, e.Name, e.Data} {
		if f != "" {
			fields = append(fields, f)
		}
	}
	return strings.Join(fields, " ")
}
