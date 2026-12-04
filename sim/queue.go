package sim

import "container/heap"

// item is one queued event. A deferred item (rank 0) keeps its original due time and sequence
// number, so it runs ahead of items first due at the same time and in its original order.
type item struct {
	at, due, seq int64
	rank         int
	fn           func()
}

type itemHeap []item

func (h itemHeap) Len() int { return len(h) }
func (h itemHeap) Less(i, j int) bool {
	a, b := h[i], h[j]
	if a.at != b.at {
		return a.at < b.at
	}
	if a.rank != b.rank {
		return a.rank < b.rank
	}
	if a.due != b.due {
		return a.due < b.due
	}
	return a.seq < b.seq
}
func (h itemHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *itemHeap) Push(x any)   { *h = append(*h, x.(item)) }
func (h *itemHeap) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}

// eventQueue orders events by (at, seq); seq grows per push, so equal times run in push order.
type eventQueue struct {
	h   itemHeap
	seq int64
}

func (q *eventQueue) push(at int64, fn func()) {
	q.seq++
	heap.Push(&q.h, item{at: at, due: at, seq: q.seq, rank: 1, fn: fn})
}

// pushDeferred re-queues a popped item at a later time, keeping its original (due, seq) order.
func (q *eventQueue) pushDeferred(at int64, it item, fn func()) {
	heap.Push(&q.h, item{at: at, due: it.due, seq: it.seq, rank: 0, fn: fn})
}

func (q *eventQueue) pop() item { return heap.Pop(&q.h).(item) }

func (q *eventQueue) len() int { return len(q.h) }

func (q *eventQueue) nextAt() int64 { return q.h[0].at }
