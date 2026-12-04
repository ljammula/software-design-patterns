package main

// owned is one row held by one hut.
type owned struct {
	node string
	row  int
}

// NonOwnerAnswers counts the reads a hut answered at a time it did not hold the row. The ledger lists
// ownership changes and answers in the order they happened.
func NonOwnerAnswers(o Outcome) int {
	var held []owned
	bad := 0
	for _, e := range o.Events {
		key := owned{e.Node, e.Row}
		switch e.Kind {
		case evGain:
			held = append(held, key)
		case evLose:
			held = without(held, key)
		case evAnswer:
			if !contains(held, key) {
				bad++
			}
		}
	}
	return bad
}

func contains(held []owned, key owned) bool {
	for _, h := range held {
		if h == key {
			return true
		}
	}
	return false
}

func without(held []owned, key owned) []owned {
	out := held[:0:0]
	for _, h := range held {
		if h != key {
			out = append(out, h)
		}
	}
	return out
}

// StaleReads counts the reads that were sent after the booking was acknowledged and still returned an older
// version of the pitch than the booking.
func StaleReads(o Outcome) int {
	if !o.WriteAcked {
		return 0
	}
	n := 0
	for _, r := range o.Reads {
		if r.SentAt > o.WriteAckedAt && r.Rec.Version < 2 {
			n++
		}
	}
	return n
}
