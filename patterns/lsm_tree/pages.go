package main

import (
	"encoding/binary"
	"slices"
	"sort"
)

// A page is a 4-byte entry count, the entries in key order, and zero padding up to the page size.
// An entry is an 8-byte key and a value of fixed size. Whatever is written, a whole page goes to disk.
const (
	pageHeader = 4
	keyBytes   = 8
	logBase    = int64(1) << 30 // log record n lives on page logBase+n
)

type entry struct {
	key uint64
	val []byte
}

func entryBytes(valueBytes int) int { return keyBytes + valueBytes }

// geometry is the page and value size of one run of the example.
type geometry struct{ pageBytes, valueBytes int }

func (g geometry) perPage() int { return (g.pageBytes - pageHeader) / entryBytes(g.valueBytes) }

func (g geometry) encode(es []entry) []byte {
	b := make([]byte, g.pageBytes)
	binary.BigEndian.PutUint32(b, uint32(len(es)))
	at := pageHeader
	for _, e := range es {
		binary.BigEndian.PutUint64(b[at:], e.key)
		copy(b[at+keyBytes:], e.val)
		at += entryBytes(g.valueBytes)
	}
	return b
}

// decode returns the entries on a page; it reports false for a page too short or a count that cannot fit.
func (g geometry) decode(b []byte) ([]entry, bool) {
	if len(b) < pageHeader {
		return nil, false
	}
	n := int(binary.BigEndian.Uint32(b))
	if n > g.perPage() || len(b) < pageHeader+n*entryBytes(g.valueBytes) {
		return nil, false
	}
	es := make([]entry, n)
	at := pageHeader
	for i := range es {
		es[i] = entry{binary.BigEndian.Uint64(b[at:]), slices.Clone(b[at+keyBytes : at+entryBytes(g.valueBytes)])}
		at += entryBytes(g.valueBytes)
	}
	return es, true
}

// find is the position of key in the sorted entries and whether it is there.
func find(es []entry, key uint64) (int, bool) {
	i := sort.Search(len(es), func(i int) bool { return es[i].key >= key })
	return i, i < len(es) && es[i].key == key
}

// upsert puts the entry in key order, replacing the one with the same key.
func upsert(es []entry, e entry) []entry {
	i, ok := find(es, e.key)
	if ok {
		es[i] = e
		return es
	}
	return slices.Insert(es, i, e)
}

// wal appends one record for each put. A record is its key, its value and an 8-byte header; it is synced
// before the put is acknowledged. A real log fills blocks, so counting only the record is the kindest
// reading for both structures.
type wal struct {
	disk       Disk
	valueBytes int
	seq        int64
}

func (w *wal) append(key uint64, value []byte) error {
	rec := make([]byte, 8+entryBytes(w.valueBytes))
	binary.BigEndian.PutUint64(rec, uint64(w.seq))
	binary.BigEndian.PutUint64(rec[8:], key)
	copy(rec[8+keyBytes:], value)
	if err := w.disk.Write(logBase+w.seq, rec); err != nil {
		return err
	}
	w.seq++
	return w.disk.Sync()
}
