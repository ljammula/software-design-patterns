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

// Workload is a run of puts, one key each, followed by lookups of keys that were put.
type Workload struct {
	Puts    []uint64
	Lookups []uint64
}

// Draw makes a workload from the world's workload stream. Keys run from 1 to keys. The first
// keys puts cover every key once, in random order, so every lookup finds something; the rest are uniform.
// It fails when puts is below keys, since some key would then have no record to find.
func Draw(r *sim.Rand, keys, puts, lookups int) (Workload, error) {
	if keys < 1 || puts < keys || lookups < 1 {
		return Workload{}, errors.New("hash_index_log: Draw needs keys >= 1, puts >= keys and lookups >= 1")
	}
	w := Workload{Puts: make([]uint64, puts), Lookups: make([]uint64, lookups)}
	for i := range w.Puts {
		w.Puts[i] = uint64(i%keys) + 1
	}
	first := w.Puts[:keys]
	r.Shuffle(len(first), func(i, j int) { first[i], first[j] = first[j], first[i] })
	for i := keys; i < puts; i++ {
		w.Puts[i] = uint64(r.Pick(keys)) + 1
	}
	for i := range w.Lookups {
		w.Lookups[i] = uint64(r.Pick(keys)) + 1
	}
	return w, nil
}

// Config chooses the structure. Every record is a key and a value of valueBytes.
type Config struct {
	Indexed   bool // a hash index from key to position, with compaction; otherwise the bare log
	PageBytes int
	Work      Workload
}

func (c Config) validate() error {
	switch {
	case c.PageBytes < recordBytes:
		return errors.New("hash_index_log: a page must hold at least one record")
	case len(c.Work.Puts) < 1 || len(c.Work.Lookups) < 1:
		return errors.New("hash_index_log: the workload needs puts and lookups")
	}
	for _, k := range append(append([]uint64(nil), c.Work.Puts...), c.Work.Lookups...) {
		if k == 0 {
			return errors.New("hash_index_log: key 0 is reserved")
		}
	}
	return nil
}

// Outcome is what the puts and the lookups cost, and whether every lookup returned the last value put.
type Outcome struct {
	Puts         int
	StoredBytes  int64 // key and value bytes the client put
	BytesWritten int64 // every byte written to disk, compaction included
	Lookups      int
	LookupReads  int64 // disk reads made by the lookups
	Wrong        int   // lookups that returned a missing or old record
	IndexBytes   int64 // memory the index holds at the end
	PagesKept    int   // pages of the log that is live at the end
	PagesWritten int   // pages written to disk over the whole run, compaction included
	CompactReads int64 // disk reads made by compaction, before the lookups start
	Compactions  int
}

// store is the structure under test.
type store interface {
	put(key uint64, value []byte) error
	get(key uint64) ([]byte, bool, error)
	settle() error // write out the records still held in memory
	stats(o *Outcome)
}

// Run puts every key of the workload, settles, then looks up every lookup key.
func Run(disk Disk, mark Marker, cfg Config) (Outcome, error) {
	if err := cfg.validate(); err != nil {
		return Outcome{}, err
	}
	d := &counted{Disk: disk}
	g := geometry{pageBytes: cfg.PageBytes}
	m := &marks{mark: mark}
	var s store = newScanStore(d, g, m)
	if cfg.Indexed {
		s = newIndexStore(d, g, m)
	}
	out := Outcome{Puts: len(cfg.Work.Puts), StoredBytes: int64(len(cfg.Work.Puts)) * recordBytes}
	last := map[uint64]int{}
	for i, k := range cfg.Work.Puts {
		if err := s.put(k, makeValue(k, i)); err != nil {
			return Outcome{}, err
		}
		last[k] = i
	}
	if err := s.settle(); err != nil {
		return Outcome{}, err
	}
	out.BytesWritten = d.bytes
	out.PagesWritten = int(d.bytes / int64(cfg.PageBytes))
	out.CompactReads = d.reads
	before := d.reads
	for _, k := range cfg.Work.Lookups {
		got, ok, err := s.get(k)
		if err != nil {
			return Outcome{}, err
		}
		if !ok || !bytes.Equal(got, makeValue(k, last[k])) {
			out.Wrong++
		}
	}
	out.Lookups, out.LookupReads = len(cfg.Work.Lookups), d.reads-before
	s.stats(&out)
	return out, nil
}

// makeValue is the value of put number n for key: bytes that differ by key, by put and by position.
func makeValue(key uint64, n int) []byte {
	v := make([]byte, valueBytes)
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

// marks names each stage the first time it happens, so a long run keeps a short log.
type marks struct {
	mark Marker
	done [5]bool
}

func (m *marks) appended() {
	if !m.done[0] {
		m.done[0] = true
		m.mark.Mark("store", "record_appended")
	}
}

func (m *marks) indexed() {
	if !m.done[1] {
		m.done[1] = true
		m.mark.Mark("store", "index_updated")
	}
}

func (m *marks) compacted() {
	if !m.done[2] {
		m.done[2] = true
		m.mark.Mark("store", "log_compacted")
	}
}

func (m *marks) scanned() {
	if !m.done[3] {
		m.done[3] = true
		m.mark.Mark("client", "log_scanned")
	}
}

func (m *marks) found() {
	if !m.done[4] {
		m.done[4] = true
		m.mark.Mark("client", "index_hit")
	}
}

// PerThousandLookups is the page reads made for every 1000 lookups.
func PerThousandLookups(o Outcome) int64 { return o.LookupReads * 1000 / int64(o.Lookups) }

// PerThousandStored is the bytes written to disk for every 1000 bytes the client stored.
func PerThousandStored(o Outcome) int64 { return o.BytesWritten * 1000 / o.StoredBytes }
