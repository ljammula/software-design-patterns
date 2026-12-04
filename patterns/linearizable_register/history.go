package main

// forever is the end time of an operation that has not returned.
const forever = int64(1) << 60

// Linearizable reports whether the history can be put in one order that respects real time and in which
// every read returns the latest value written before it (the register starts at green). An unfinished
// write may take effect or not; an unfinished read returned nothing and is left out. It tries every
// order, so it is meant for histories of a handful of operations.
func Linearizable(ops []Op) bool {
	var list []Op
	for _, o := range ops {
		if !o.Done && !o.Write {
			continue
		}
		if !o.Done {
			o.End = forever
		}
		list = append(list, o)
	}
	return place(list, make([]bool, len(list)), green)
}

// place tries to order the unplaced operations after those already placed, with cur as the register value.
func place(ops []Op, placed []bool, cur int) bool {
	if allRequiredPlaced(ops, placed) {
		return true
	}
	for i, o := range ops {
		if placed[i] || !ready(ops, placed, i) {
			continue
		}
		next := cur
		if o.Write {
			next = o.Value
		} else if o.Value != cur {
			continue
		}
		placed[i] = true
		ok := place(ops, placed, next)
		placed[i] = false
		if ok {
			return true
		}
	}
	return false
}

// ready is true when no unplaced operation finished before op i started.
func ready(ops []Op, placed []bool, i int) bool {
	for j, other := range ops {
		if !placed[j] && j != i && other.End < ops[i].Start {
			return false
		}
	}
	return true
}

// allRequiredPlaced is true when only unfinished writes are left.
func allRequiredPlaced(ops []Op, placed []bool) bool {
	for i, o := range ops {
		if !placed[i] && o.End != forever {
			return false
		}
	}
	return true
}
