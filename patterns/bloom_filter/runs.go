package main

import (
	"encoding/binary"
	"sort"
)

// A record is an 8-byte key and a value of valueBytes. A page holds whole records in key order, packed
// from its start and zero padded; key 0 is never used, so a zero key marks an empty slot.
const (
	keyBytes    = 8
	valueBytes  = 32
	recordBytes = keyBytes + valueBytes
	runStride   = int64(1) << 20 // run r starts at page r * runStride
)

type geometry struct{ pageBytes int }

func (g geometry) perPage() int { return g.pageBytes / recordBytes }

func (g geometry) encode(keys []uint64) []byte {
	b := make([]byte, g.pageBytes)
	for i, k := range keys {
		at := i * recordBytes
		binary.BigEndian.PutUint64(b[at:], k)
		copy(b[at+keyBytes:], makeValue(k))
	}
	return b
}

// find returns the value stored with key on the page.
func (g geometry) find(b []byte, key uint64) ([]byte, bool) {
	for at := 0; at+recordBytes <= len(b) && at/recordBytes < g.perPage(); at += recordBytes {
		k := binary.BigEndian.Uint64(b[at:])
		if k == 0 {
			break
		}
		if k == key {
			return append([]byte(nil), b[at+keyBytes:at+recordBytes]...), true
		}
	}
	return nil, false
}

// run is one sorted file of records. fence holds the first key of each page and stays in memory, so a
// lookup knows which one page could hold a key. filter is nil when there is no Bloom filter.
type run struct {
	first  int64
	fence  []uint64
	filter *filter
}

// pageFor is the page that could hold key, and false when key is below the run's first key.
func (r *run) pageFor(key uint64) (int64, bool) {
	i := sort.Search(len(r.fence), func(i int) bool { return r.fence[i] > key })
	if i == 0 {
		return 0, false
	}
	return r.first + int64(i-1), true
}

// runSet is the runs of one store, newest first.
type runSet struct {
	disk        Disk
	g           geometry
	runs        []*run
	wasted      int64
	fenceSkips  int64
	filterSkips int64
}

// newRunSet writes each run to disk and syncs it, and builds the fences and, if asked, the filters.
func newRunSet(d Disk, g geometry, cfg Config) (*runSet, error) {
	s := &runSet{disk: d, g: g}
	for i, keys := range cfg.Work.Runs {
		r := &run{first: int64(i) * runStride}
		for p := 0; p*g.perPage() < len(keys); p++ {
			page := keys[p*g.perPage() : min(len(keys), (p+1)*g.perPage())]
			r.fence = append(r.fence, page[0])
			if err := d.Write(r.first+int64(p), g.encode(page)); err != nil {
				return nil, err
			}
		}
		if err := d.Sync(); err != nil {
			return nil, err
		}
		if cfg.Bloom {
			r.filter = newFilter(keys, cfg.BitsPerKey, uint64(i+1))
		}
		s.runs = append(s.runs, r)
	}
	return s, nil
}

func (s *runSet) filterBytes() int64 {
	total := int64(0)
	for _, r := range s.runs {
		if r.filter != nil {
			total += r.filter.memory()
		}
	}
	return total
}

// get asks each run in turn, newest first, and stops at the first that holds the key.
func (s *runSet) get(key uint64) ([]byte, bool, error) {
	for _, r := range s.runs {
		val, found, err := s.probe(r, key)
		if err != nil || found {
			return val, found, err
		}
	}
	return nil, false, nil
}

// probe asks one run. A key below the run's first key is ruled out by the fence in memory. Otherwise a filter that
// says no saves the read, and any other check reads the page that could hold the key.
func (s *runSet) probe(r *run, key uint64) ([]byte, bool, error) {
	page, ok := r.pageFor(key)
	if !ok {
		s.fenceSkips++
		return nil, false, nil
	}
	if r.filter != nil && !r.filter.maybe(key) {
		s.filterSkips++
		return nil, false, nil
	}
	raw, _, err := s.disk.Read(page)
	if err != nil {
		return nil, false, err
	}
	val, found := s.g.find(raw, key)
	if !found {
		s.wasted++
	}
	return val, found, nil
}
