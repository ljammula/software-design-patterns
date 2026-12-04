package sim

import (
	"fmt"
	"testing"
)

type tracer struct {
	w    *World
	name string
}

func (tr *tracer) Receive(string, any) {}

func TestScenarioAPinnedLog(t *testing.T) {
	w := NewWorld(12, Options{Faults: []Fault{Partition("a", "c", 8, 18), Drop("b", "c", 0, 100, 500)}})
	for _, n := range []string{"a", "b", "c"} {
		w.AddNode(n, &tracer{w: w, name: n})
	}
	script := []struct {
		at       int64
		from, to string
	}{{0, "a", "b"}, {4, "b", "c"}, {9, "a", "c"}, {12, "c", "a"}, {16, "b", "c"}, {22, "a", "c"}}
	for i, s := range script {
		w.After(s.from, s.at, func() { w.Send(s.from, s.to, map[string]int{"seq": i, "at": int(s.at)}) })
	}
	w.Log.Mark("a", "start")
	w.Run(100)
	golden(t, "scenario_a.log", w.Log.Text())
}

type diskNode struct {
	w *World
	d *Disk
}

func (n *diskNode) Receive(string, any) {}

func (n *diskNode) Restart() {
	for p := int64(1); p <= 4; p++ {
		data, ok, err := n.d.Read(p)
		n.w.Log.Mark("n", fmt.Sprintf("page%d=%q ok=%v err=%v", p, data, ok, err))
	}
}

func TestScenarioBPinnedLog(t *testing.T) {
	w := NewWorld(5, Options{TornPages: true, Faults: []Fault{CrashAfter("n", 6)}})
	n := &diskNode{w: w, d: w.Disk("n")}
	w.AddNode("n", n)
	w.After("n", 3, func() {
		page := func(c byte) []byte { return []byte{c, c, c, c, c, c, c, c} }
		steps := []error{
			n.d.Write(1, page('A')), n.d.Write(2, page('B')), n.d.Sync(),
			n.d.Write(3, page('C')), n.d.Write(4, page('D')), n.d.Write(1, page('X')),
			n.d.Write(2, page('Y')),
		}
		w.Log.Mark("n", fmt.Sprint("last=", steps[len(steps)-1]))
	})
	w.Run(100)
	golden(t, "scenario_b.log", w.Log.Text())
}
