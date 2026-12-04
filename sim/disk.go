package sim

import (
	"errors"
	"fmt"
)

// ErrCrashed is returned by disk operations once the node has crashed.
var ErrCrashed = errors.New("sim: node crashed")

type pending struct {
	page int64
	data []byte
}

// Disk is one node's page store with an unsynced write buffer.
type Disk struct {
	w       *World
	node    string
	durable map[int64][]byte
	buf     []pending
	ops     int64
	fired   map[int]bool // CrashAfter faults (by index) that already fired
}

// Disk returns the node's disk, creating it on first use.
func (w *World) Disk(name string) *Disk {
	d, ok := w.disks[name]
	if !ok {
		d = &Disk{w: w, node: name, durable: map[int64][]byte{}, fired: map[int]bool{}}
		w.disks[name] = d
	}
	return d
}

// begin checks that the node is up and that no CrashAfter fault stops this operation.
func (d *Disk) begin() error {
	if d.w.node(d.node).downs > 0 {
		return ErrCrashed
	}
	stopped := false
	for i, f := range d.w.opts.Faults {
		if f.Kind == FaultCrashAfter && f.A == d.node && !d.fired[i] && d.ops == f.N {
			d.fired[i] = true
			stopped = true
		}
	}
	if stopped {
		d.crashAfterOp()
		return ErrCrashed
	}
	d.ops++
	return nil
}

// crashAfterOp takes the node down as one crash cause that ends crashAfterRestartMs later.
func (d *Disk) crashAfterOp() {
	name := d.node
	d.w.addCrashCause(name)
	d.w.q.push(d.w.now+crashAfterRestartMs, func() { d.w.removeCrashCause(name) })
}

func (d *Disk) log(name, data string) { d.w.Log.add(KindDisk, d.node, "", name, data) }

// Write buffers data for page; it is durable only after Sync.
func (d *Disk) Write(page int64, data []byte) error {
	if err := d.begin(); err != nil {
		return err
	}
	cp := append([]byte(nil), data...)
	d.buf = append(d.buf, pending{page: page, data: cp})
	d.w.Metrics.Add("disk_pages_written", 1)
	d.w.Metrics.Add("disk_bytes_written", int64(len(cp)))
	d.log("write", fmt.Sprintf("page=%d bytes=%d", page, len(cp)))
	return nil
}

// Read returns the page, seeing buffered writes. The bool is false when the page was never written.
func (d *Disk) Read(page int64) ([]byte, bool, error) {
	if err := d.begin(); err != nil {
		return nil, false, err
	}
	data, ok := d.lookup(page)
	d.w.Metrics.Add("disk_pages_read", 1)
	d.log("read", fmt.Sprintf("page=%d bytes=%d", page, len(data)))
	return append([]byte(nil), data...), ok, nil
}

func (d *Disk) lookup(page int64) ([]byte, bool) {
	for i := len(d.buf) - 1; i >= 0; i-- {
		if d.buf[i].page == page {
			return d.buf[i].data, true
		}
	}
	data, ok := d.durable[page]
	return data, ok
}

// Sync makes every buffered write durable.
func (d *Disk) Sync() error {
	if err := d.begin(); err != nil {
		return err
	}
	for _, p := range d.buf {
		d.durable[p.page] = p.data
	}
	d.buf = nil
	d.w.Metrics.Add("disk_syncs", 1)
	d.log("sync", "")
	return nil
}

// crash applies the unsynced-write rule: each buffered write survives with probability 1/2 and
// survivors apply in write order. The last survivor is torn against the bytes durable at that moment.
func (d *Disk) crash() {
	r := d.w.Stream("disk")
	lastSurvivor := -1
	survives := make([]bool, len(d.buf))
	for i := range d.buf {
		survives[i] = r.PerThousand(500)
		if survives[i] {
			lastSurvivor = i
		}
	}
	for i, p := range d.buf {
		if !survives[i] {
			continue
		}
		data := p.data
		if d.w.opts.TornPages && i == lastSurvivor {
			data = tear(p.data, d.durable[p.page])
		}
		d.durable[p.page] = data
	}
	d.buf = nil
}

// tear keeps the first half of next and fills the rest from prev, zero-padded.
func tear(next, prev []byte) []byte {
	out := make([]byte, len(next))
	half := len(next) / 2
	copy(out, next[:half])
	if half < len(prev) {
		copy(out[half:], prev[half:])
	}
	return out
}

// Durable returns a copy of the pages that are durable now, without counting a disk operation and
// without a CrashAfter fault able to stop it. Buffered writes are not included. It is for a checker that
// asks what a restart would find, not for a node's own code.
func (d *Disk) Durable() map[int64][]byte {
	out := make(map[int64][]byte, len(d.durable))
	for _, page := range SortedKeys(d.durable) {
		out[page] = append([]byte(nil), d.durable[page]...)
	}
	return out
}
