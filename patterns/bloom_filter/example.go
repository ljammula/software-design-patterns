package main

import (
	"bytes"
	"errors"
	"slices"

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

// Workload is the keys in each run, newest run first, and the keys that are asked for.
type Workload struct {
	Runs    [][]uint64
	Lookups []uint64
}

const keySpace = int64(1) << 48

// Draw makes a workload from the world's workload stream: runs sets of perRun distinct keys drawn from
// a huge key space, each sorted, and lookups keys in random order: lookups * hitPerThousand / 1000 of them
// are stored keys and the rest were never stored.
func Draw(r *sim.Rand, runs, perRun, lookups int, hitPerThousand int64) Workload {
	w := Workload{Runs: make([][]uint64, runs)}
	stored := map[uint64]bool{}
	var all []uint64
	for i := range w.Runs {
		for len(w.Runs[i]) < perRun {
			k := uint64(r.Between(1, keySpace))
			if !stored[k] {
				stored[k] = true
				w.Runs[i] = append(w.Runs[i], k)
				all = append(all, k)
			}
		}
		slices.Sort(w.Runs[i])
	}
	hits := lookups * int(hitPerThousand) / 1000
	for len(w.Lookups) < lookups {
		if len(w.Lookups) < hits {
			w.Lookups = append(w.Lookups, all[r.Pick(len(all))])
		} else if k := uint64(r.Between(1, keySpace)); !stored[k] {
			w.Lookups = append(w.Lookups, k)
		}
	}
	r.Shuffle(len(w.Lookups), func(i, j int) { w.Lookups[i], w.Lookups[j] = w.Lookups[j], w.Lookups[i] })
	return w
}

// Config chooses the structure. Every record is a key and a value of valueBytes.
type Config struct {
	Bloom      bool // a Bloom filter for each run, asked before the run's page is read
	BitsPerKey int  // filter bits for each key in a run, used when Bloom is set
	PageBytes  int
	Work       Workload
}

func (c Config) validate() error {
	switch {
	case c.PageBytes < recordBytes:
		return errors.New("bloom_filter: a page must hold at least one record")
	case c.Bloom && c.BitsPerKey < 1:
		return errors.New("bloom_filter: BitsPerKey must be at least 1")
	case len(c.Work.Runs) < 1 || len(c.Work.Lookups) < 1:
		return errors.New("bloom_filter: the workload needs runs and lookups")
	}
	for _, run := range c.Work.Runs {
		if len(run) < 1 || slices.Contains(run, 0) || !slices.IsSorted(run) {
			return errors.New("bloom_filter: a run needs sorted keys, none of them 0")
		}
	}
	return nil
}

// Outcome is what the lookups cost, and whether each one answered correctly.
type Outcome struct {
	Lookups     int
	LookupReads int64 // disk reads made by the lookups
	Wasted      int64 // reads of a page that did not hold the key
	FenceSkips  int64 // runs ruled out by the in-memory first keys of the pages, before any filter is asked
	FilterSkips int64 // runs the filter ruled out without a read: a no for a key the run lacks
	Wrong       int   // lookups that answered wrongly: missing a stored key, or finding an unstored one
	FilterBytes int64
	Absent      int64 // empty checks: runs that lacked the key and passed the fence, so the filter or a read had to decide
}

// Run writes the runs, then looks up every lookup key, newest run first, and stops at the first run that holds it.
func Run(disk Disk, mark Marker, cfg Config) (Outcome, error) {
	if err := cfg.validate(); err != nil {
		return Outcome{}, err
	}
	d := &counted{Disk: disk}
	s, err := newRunSet(d, geometry{pageBytes: cfg.PageBytes}, cfg)
	if err != nil {
		return Outcome{}, err
	}
	mark.Mark("store", "runs_written")
	if cfg.Bloom {
		mark.Mark("store", "filters_built")
	}
	truth := map[uint64]bool{}
	for _, run := range cfg.Work.Runs {
		for _, k := range run {
			truth[k] = true
		}
	}
	out := Outcome{Lookups: len(cfg.Work.Lookups), FilterBytes: s.filterBytes()}
	m := &lookupMarks{mark: mark}
	for _, k := range cfg.Work.Lookups {
		val, found, err := s.get(k)
		if err != nil {
			return Outcome{}, err
		}
		m.seen(found)
		if found != truth[k] || (found && !bytes.Equal(val, makeValue(k))) {
			out.Wrong++
		}
	}
	out.LookupReads, out.Wasted = d.reads, s.wasted
	out.FenceSkips, out.FilterSkips = s.fenceSkips, s.filterSkips
	out.Absent = s.filterSkips + s.wasted
	return out, nil
}

// makeValue is the value stored with key.
func makeValue(key uint64) []byte {
	v := make([]byte, valueBytes)
	for i := range v {
		v[i] = byte(key>>3 + uint64(i)*5)
	}
	return v
}

// counted counts the disk reads made through it. The runs are written before the lookups start,
// so only the lookups' reads count.
type counted struct {
	Disk
	reads int64
}

func (c *counted) Read(page int64) ([]byte, bool, error) {
	c.reads++
	return c.Disk.Read(page)
}

// lookupMarks names the first lookup that found nothing and the first that found a record.
type lookupMarks struct {
	mark        Marker
	absent, hit bool
}

func (m *lookupMarks) seen(found bool) {
	switch {
	case found && !m.hit:
		m.hit = true
		m.mark.Mark("client", "present_lookup")
	case !found && !m.absent:
		m.absent = true
		m.mark.Mark("client", "absent_lookup")
	}
}

// PerThousandLookups is the page reads made for every 1000 lookups.
func PerThousandLookups(o Outcome) int64 { return o.LookupReads * 1000 / int64(o.Lookups) }

// FalsePositivePerThousand is, for every 1000 empty checks (a run that lacks the key and passed the fence),
// how many ended in a page read. Runs the fence ruled out are not counted. With no filter every empty check
// reads. It is 0 when no empty check was made.
func FalsePositivePerThousand(o Outcome) int64 {
	if o.Absent == 0 {
		return 0
	}
	return o.Wasted * 1000 / o.Absent
}
