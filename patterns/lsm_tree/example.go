package main

import (
	"bytes"
	"errors"

	"github.com/ljammula/software-design-patterns/sim"
)

// Disk is the page store the example needs.
type Disk interface {
	Write(page int64, data []byte) error
	Read(page int64) ([]byte, bool, error)
	Sync() error
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Workload is a run of small random puts followed by lookups of keys that were put.
type Workload struct {
	Puts    []uint64
	Lookups []uint64
}

// Draw makes a workload from the world's workload stream: keys are uniform from 1 to keyspace,
// and each lookup asks for a key drawn from the puts.
func Draw(r *sim.Rand, keyspace, puts, lookups int) Workload {
	w := Workload{Puts: make([]uint64, puts), Lookups: make([]uint64, lookups)}
	for i := range w.Puts {
		w.Puts[i] = uint64(r.Pick(keyspace)) + 1
	}
	for i := range w.Lookups {
		w.Lookups[i] = w.Puts[r.Pick(puts)]
	}
	return w
}

// Config chooses the structure and its sizes. Every key is 8 bytes and every value ValueBytes.
type Config struct {
	LSM          bool // a memtable and sorted runs; otherwise a B-tree changed in place, with a log
	PageBytes    int
	ValueBytes   int
	MemtableKeys int // distinct keys the memtable holds before it is written out
	Work         Workload
}

func (c Config) validate() error {
	switch {
	case c.ValueBytes < 1:
		return errors.New("lsm_tree: ValueBytes must be at least 1")
	case c.PageBytes < pageHeader+2*entryBytes(c.ValueBytes):
		return errors.New("lsm_tree: a page must hold at least two entries")
	case c.MemtableKeys < 1:
		return errors.New("lsm_tree: MemtableKeys must be at least 1")
	case len(c.Work.Puts) < 1 || len(c.Work.Lookups) < 1:
		return errors.New("lsm_tree: the workload needs puts and lookups")
	}
	for _, k := range append(append([]uint64(nil), c.Work.Puts...), c.Work.Lookups...) {
		if k == 0 {
			return errors.New("lsm_tree: key 0 is reserved")
		}
	}
	return nil
}

// Outcome is what the puts and the lookups cost, and whether every lookup returned the last value put.
type Outcome struct {
	Puts         int
	StoredBytes  int64 // key and value bytes the client put
	BytesWritten int64 // every byte written to disk, the log included
	Lookups      int
	LookupReads  int64 // disk reads made by the lookups
	Wrong        int   // lookups that returned a missing or old value
	Runs         int   // sorted runs left on disk (LSM only)
	Merges       int   // compactions done (LSM only)
}

// store is the structure under test.
type store interface {
	put(key uint64, value []byte) error
	get(key uint64) ([]byte, bool, error)
	settle() error // make everything held in memory durable in its final place
	stats(o *Outcome)
}

// Run puts every key of the workload, settles, then looks up every lookup key.
func Run(disk Disk, mark Marker, cfg Config) (Outcome, error) {
	if err := cfg.validate(); err != nil {
		return Outcome{}, err
	}
	d := &counted{Disk: disk}
	g := geometry{pageBytes: cfg.PageBytes, valueBytes: cfg.ValueBytes}
	w := &wal{disk: d, valueBytes: cfg.ValueBytes}
	var s store = newBTree(d, g, w, mark)
	if cfg.LSM {
		s = newLSM(d, g, w, mark, cfg.MemtableKeys)
	}
	out := Outcome{Puts: len(cfg.Work.Puts), StoredBytes: int64(len(cfg.Work.Puts)) * int64(entryBytes(cfg.ValueBytes))}
	last := map[uint64]int{}
	for i, k := range cfg.Work.Puts {
		if err := s.put(k, makeValue(k, i, cfg.ValueBytes)); err != nil {
			return Outcome{}, err
		}
		last[k] = i
	}
	if err := s.settle(); err != nil {
		return Outcome{}, err
	}
	out.BytesWritten = d.bytes
	before := d.reads
	for _, k := range cfg.Work.Lookups {
		got, ok, err := s.get(k)
		if err != nil {
			return Outcome{}, err
		}
		if !ok || !bytes.Equal(got, makeValue(k, last[k], cfg.ValueBytes)) {
			out.Wrong++
		}
	}
	out.Lookups, out.LookupReads = len(cfg.Work.Lookups), d.reads-before
	s.stats(&out)
	return out, nil
}

// makeValue is the value of put number n for key: bytes that differ by key, by put and by position.
func makeValue(key uint64, n, size int) []byte {
	v := make([]byte, size)
	for i := range v {
		v[i] = byte(key + uint64(n)*7 + uint64(i))
	}
	return v
}

// counted counts the disk reads and the bytes written made through it.
type counted struct {
	Disk
	reads, bytes int64
}

func (c *counted) Read(page int64) ([]byte, bool, error) {
	c.reads++
	return c.Disk.Read(page)
}

func (c *counted) Write(page int64, data []byte) error {
	c.bytes += int64(len(data))
	return c.Disk.Write(page, data)
}

// once marks each stage the first time only, so a long run keeps a short log.
type once struct {
	mark Marker
	done [4]bool
}

// first is true the first time it is called for a stage.
func (o *once) first(slot int) bool {
	was := o.done[slot]
	o.done[slot] = true
	return !was
}

// PerThousandStored is the bytes written to disk for every 1000 bytes the client stored.
func PerThousandStored(o Outcome) int64 { return o.BytesWritten * 1000 / o.StoredBytes }

// PerThousandLookups is the page reads made for every 1000 lookups.
func PerThousandLookups(o Outcome) int64 { return o.LookupReads * 1000 / int64(o.Lookups) }
