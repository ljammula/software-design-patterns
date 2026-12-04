package main

import (
	"encoding/binary"
	"errors"
)

const (
	fanout       = 4                   // runs of one size that are merged into one run of the next size
	manifestBase = logBase - (1 << 20) // the manifest page or pages
)

// run is a sorted run on disk: whole pages from first, and in memory the lowest key of each page and the highest key.
type run struct {
	first  int64
	lows   []uint64
	maxKey uint64
}

// lsm holds recent puts in a sorted memtable. A full memtable is written as one sorted run; when fanout
// runs of one size exist they merge into one run of the next size. Pages are never changed once written.
type lsm struct {
	disk   Disk
	g      geometry
	log    *wal
	marks  once
	memCap int
	mem    []entry
	tiers  [][]run // tiers[t] holds runs oldest first; tier t+1 is older than tier t
	next   int64
	merges int
}

func newLSM(d Disk, g geometry, w *wal, m Marker, memKeys int) *lsm {
	return &lsm{disk: d, g: g, log: w, marks: once{mark: m}, memCap: memKeys, next: 1}
}

func (l *lsm) put(key uint64, value []byte) error {
	if err := l.log.append(key, value); err != nil {
		return err
	}
	l.mem = upsert(l.mem, entry{key, value})
	if len(l.mem) < l.memCap {
		return nil
	}
	return l.flush()
}

// flush writes the memtable as a new run in tier 0, then merges what has piled up.
func (l *lsm) flush() error {
	if len(l.mem) == 0 {
		return nil
	}
	r, err := l.writeRun(l.mem)
	if err != nil {
		return err
	}
	l.mem = nil
	if l.marks.first(0) {
		l.marks.mark.Mark("tree", "run_flushed")
	}
	if len(l.tiers) == 0 {
		l.tiers = [][]run{nil}
	}
	l.tiers[0] = append(l.tiers[0], r)
	if err := l.writeManifest(); err != nil {
		return err
	}
	return l.compact()
}

// writeRun writes sorted entries to fresh pages, one whole page at a time, and syncs.
func (l *lsm) writeRun(es []entry) (run, error) {
	r := run{first: l.next, maxKey: es[len(es)-1].key}
	for len(es) > 0 {
		n := min(len(es), l.g.perPage())
		r.lows = append(r.lows, es[0].key)
		if err := l.disk.Write(l.next, l.g.encode(es[:n])); err != nil {
			return run{}, err
		}
		l.next++
		es = es[n:]
	}
	return r, l.disk.Sync()
}

// compact merges every tier that holds fanout runs into one run of the next tier.
func (l *lsm) compact() error {
	for t := 0; t < len(l.tiers); t++ {
		if len(l.tiers[t]) < fanout {
			continue
		}
		merged, err := l.merge(l.tiers[t])
		if err != nil {
			return err
		}
		l.tiers[t] = nil
		if t+1 == len(l.tiers) {
			l.tiers = append(l.tiers, nil)
		}
		l.tiers[t+1] = append(l.tiers[t+1], merged)
		l.merges++
		if err := l.writeManifest(); err != nil {
			return err
		}
		if l.marks.first(1) {
			l.marks.mark.Mark("tree", "runs_merged")
		}
	}
	return nil
}

// merge reads the runs, oldest first, keeps the newest entry for each key and writes one run.
func (l *lsm) merge(runs []run) (run, error) {
	var acc []entry
	for _, r := range runs {
		es, err := l.readRun(r)
		if err != nil {
			return run{}, err
		}
		acc = mergeNewer(acc, es)
	}
	return l.writeRun(acc)
}

func (l *lsm) readRun(r run) ([]entry, error) {
	var all []entry
	for p := range r.lows {
		es, err := l.readPage(r.first + int64(p))
		if err != nil {
			return nil, err
		}
		all = append(all, es...)
	}
	return all, nil
}

func (l *lsm) readPage(page int64) ([]entry, error) {
	raw, ok, err := l.disk.Read(page)
	if err != nil {
		return nil, err
	}
	es, good := l.g.decode(raw)
	if !ok || !good {
		return nil, errors.New("lsm_tree: unreadable run page")
	}
	return es, nil
}

// mergeNewer merges two sorted lists; on equal keys the entry of newer wins.
func mergeNewer(older, newer []entry) []entry {
	out := make([]entry, 0, len(older)+len(newer))
	i, j := 0, 0
	for i < len(older) || j < len(newer) {
		switch {
		case j == len(newer) || (i < len(older) && older[i].key < newer[j].key):
			out = append(out, older[i])
			i++
		case i == len(older) || newer[j].key < older[i].key:
			out = append(out, newer[j])
			j++
		default:
			out = append(out, newer[j])
			i, j = i+1, j+1
		}
	}
	return out
}

// get looks in the memtable, then in each run from the newest to the oldest. A run is read only when
// the key falls inside its range, and then only the one page the in-memory index points to.
func (l *lsm) get(key uint64) ([]byte, bool, error) {
	if l.marks.first(2) {
		l.marks.mark.Mark("client", "key_found")
	}
	if i, ok := find(l.mem, key); ok {
		return l.mem[i].val, true, nil
	}
	for t := range l.tiers {
		for i := len(l.tiers[t]) - 1; i >= 0; i-- {
			val, ok, err := l.lookIn(l.tiers[t][i], key)
			if err != nil || ok {
				return val, ok, err
			}
		}
	}
	return nil, false, nil
}

func (l *lsm) lookIn(r run, key uint64) ([]byte, bool, error) {
	if key < r.lows[0] || key > r.maxKey {
		return nil, false, nil
	}
	p := 0
	for p+1 < len(r.lows) && r.lows[p+1] <= key {
		p++
	}
	es, err := l.readPage(r.first + int64(p))
	if err != nil {
		return nil, false, err
	}
	if i, ok := find(es, key); ok {
		return es[i].val, true, nil
	}
	return nil, false, nil
}

// settle writes what is left in the memtable as a final run, so every put is on disk in a run.
func (l *lsm) settle() error { return l.flush() }

func (l *lsm) stats(o *Outcome) {
	for _, t := range l.tiers {
		o.Runs += len(t)
	}
	o.Merges = l.merges
}

// writeManifest writes the list of live runs, each with its first page, its page count, its highest key and
// the lowest key of each of its pages, then syncs. A real LSM persists this index so a restart can find
// its runs; the manifest is the commit of a flush or a merge. It takes as many whole pages as it needs.
func (l *lsm) writeManifest() error {
	var b []byte
	for _, tier := range l.tiers {
		for _, r := range tier {
			b = binary.BigEndian.AppendUint64(b, uint64(r.first))
			b = binary.BigEndian.AppendUint32(b, uint32(len(r.lows)))
			b = binary.BigEndian.AppendUint64(b, r.maxKey)
			for _, low := range r.lows {
				b = binary.BigEndian.AppendUint64(b, low)
			}
		}
	}
	for i := 0; i == 0 || i*l.g.pageBytes < len(b); i++ {
		page := make([]byte, l.g.pageBytes)
		copy(page, b[min(len(b), i*l.g.pageBytes):])
		if err := l.disk.Write(manifestBase+int64(i), page); err != nil {
			return err
		}
	}
	return l.disk.Sync()
}
