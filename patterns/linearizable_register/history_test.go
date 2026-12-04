package main

import "testing"

func w(start, end int64, v int) Op {
	return Op{Client: "w", Write: true, Value: v, Start: start, End: end, Done: true}
}
func r(start, end int64, v int) Op {
	return Op{Client: "r", Value: v, Start: start, End: end, Done: true}
}

func pendingWrite(start int64, v int) Op { return Op{Client: "w", Write: true, Value: v, Start: start} }

func TestLinearizableHistories(t *testing.T) {
	cases := []struct {
		name string
		ops  []Op
		want bool
	}{
		{"empty", nil, true},
		{"read of the initial value", []Op{r(0, 5, green)}, true},
		{"read after a finished write sees it", []Op{w(0, 10, red), r(20, 30, red)}, true},
		{"read after a finished write misses it", []Op{w(0, 10, red), r(20, 30, green)}, false},
		{"read of a value nobody wrote", []Op{r(0, 5, 7)}, false},
		{"read during a write may see either value", []Op{w(0, 50, red), r(10, 20, green)}, true},
		{"read during a write may see the new value", []Op{w(0, 50, red), r(10, 20, red)}, true},
		{"new then old, the reads one after the other", []Op{w(0, 100, red), r(10, 20, red), r(30, 40, green)}, false},
		{"old then new, the reads one after the other", []Op{w(0, 100, red), r(10, 20, green), r(30, 40, red)}, true},
		{"new then old, the reads overlap", []Op{w(0, 100, red), r(10, 40, red), r(30, 50, green)}, true},
		{"an unfinished write may be seen", []Op{pendingWrite(0, red), r(10, 20, red)}, true},
		{"an unfinished write may be unseen", []Op{pendingWrite(0, red), r(10, 20, green)}, true},
		{"an unfinished write seen then unseen", []Op{pendingWrite(0, red), r(10, 20, red), r(30, 40, green)}, false},
		{"an unfinished read says nothing", []Op{w(0, 10, red), {Client: "r", Start: 20, Value: green}}, true},
		{"two reads cannot see a write that starts after them", []Op{r(0, 5, red), w(10, 20, red)}, false},
	}
	for _, tc := range cases {
		if got := Linearizable(tc.ops); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestLinearizableDoesNotChangeItsInput(t *testing.T) {
	ops := []Op{pendingWrite(0, red), r(10, 20, red)}
	Linearizable(ops)
	if ops[0].End != 0 || ops[0].Done {
		t.Fatalf("input changed: %+v", ops[0])
	}
}
