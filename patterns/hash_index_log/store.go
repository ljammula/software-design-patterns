package main

import "encoding/binary"

// A record is an 8-byte key and a value of valueBytes. A page holds whole records, packed from its
// start, and is zero padded to the page size; key 0 is never used, so a zero key marks an empty slot.
const (
	keyBytes    = 8
	valueBytes  = 32
	recordBytes = keyBytes + valueBytes

	// indexEntryBytes is what the index holds in memory for one key: the key, its position and the
	// table's own overhead, 8 bytes each.
	indexEntryBytes = 24

	// compaction runs once the log holds twice the records it needs, and the dead records fill at least this many pages
	compactRatio     = 2
	compactDeadPages = 4
)

type record struct {
	key uint64
	val []byte
}

type geometry struct{ pageBytes int }

func (g geometry) perPage() int { return g.pageBytes / recordBytes }

func (g geometry) encode(rs []record) []byte {
	b := make([]byte, g.pageBytes)
	for i, r := range rs {
		at := i * recordBytes
		binary.BigEndian.PutUint64(b[at:], r.key)
		copy(b[at+keyBytes:], r.val)
	}
	return b
}

// decode returns the records on a page; a page shorter than the geometry is read as far as it goes.
func (g geometry) decode(b []byte) []record {
	var rs []record
	for at := 0; at+recordBytes <= len(b) && len(rs) < g.perPage(); at += recordBytes {
		key := binary.BigEndian.Uint64(b[at:])
		if key == 0 {
			break
		}
		rs = append(rs, record{key: key, val: append([]byte(nil), b[at+keyBytes:at+recordBytes]...)})
	}
	return rs
}

// pageAlloc hands out page numbers that are never reused, so a new log never overwrites the old one.
type pageAlloc struct{ next int64 }

func (a *pageAlloc) take() int64 {
	a.next++
	return a.next
}

// logFile is an append-only run of records. Full pages go to disk; the last records wait in memory until
// the page fills or the file is settled. Record n sits on page n / perPage, slot n % perPage.
type logFile struct {
	disk  Disk
	alloc *pageAlloc
	g     geometry
	pages []int64
	tail  []record
}

func (l *logFile) count() int { return len(l.pages)*l.g.perPage() + len(l.tail) }

// append adds a record and returns its number.
func (l *logFile) append(r record) (int, error) {
	n := l.count()
	l.tail = append(l.tail, r)
	if len(l.tail) < l.g.perPage() {
		return n, nil
	}
	return n, l.flush()
}

// flush writes the waiting records as one page. A file is flushed short only once, when it is settled.
func (l *logFile) flush() error {
	if len(l.tail) == 0 {
		return nil
	}
	p := l.alloc.take()
	if err := l.disk.Write(p, l.g.encode(l.tail)); err != nil {
		return err
	}
	if err := l.disk.Sync(); err != nil {
		return err
	}
	l.pages, l.tail = append(l.pages, p), nil
	return nil
}

// page returns the records of page number i of the file, from memory when it is the waiting tail.
func (l *logFile) page(i int) ([]record, error) {
	if i == len(l.pages) {
		return l.tail, nil
	}
	raw, _, err := l.disk.Read(l.pages[i])
	return l.g.decode(raw), err
}

// at returns record n, reading its page.
func (l *logFile) at(n int) (record, error) {
	rs, err := l.page(n / l.g.perPage())
	if err != nil || n%l.g.perPage() >= len(rs) {
		return record{}, err
	}
	return rs[n%l.g.perPage()], nil
}

// scanStore is the bare log: a lookup reads back from the newest page until it meets the key.
type scanStore struct {
	log *logFile
	m   *marks
}

func newScanStore(d Disk, g geometry, m *marks) *scanStore {
	return &scanStore{log: &logFile{disk: d, alloc: &pageAlloc{}, g: g}, m: m}
}

func (s *scanStore) put(key uint64, value []byte) error {
	s.m.appended()
	_, err := s.log.append(record{key, value})
	return err
}

func (s *scanStore) settle() error { return s.log.flush() }

func (s *scanStore) get(key uint64) ([]byte, bool, error) {
	s.m.scanned()
	for i := len(s.log.pages); i >= 0; i-- {
		rs, err := s.log.page(i)
		if err != nil {
			return nil, false, err
		}
		for j := len(rs) - 1; j >= 0; j-- {
			if rs[j].key == key {
				return rs[j].val, true, nil
			}
		}
	}
	return nil, false, nil
}

func (s *scanStore) stats(o *Outcome) { o.PagesKept = len(s.log.pages) }

// indexStore keeps a hash index from each key to the number of its newest record in the log, and
// rewrites the log without its dead records when they pile up.
type indexStore struct {
	log         *logFile
	index       map[uint64]int
	m           *marks
	compactions int
}

func newIndexStore(d Disk, g geometry, m *marks) *indexStore {
	return &indexStore{log: &logFile{disk: d, alloc: &pageAlloc{}, g: g}, index: map[uint64]int{}, m: m}
}

func (s *indexStore) put(key uint64, value []byte) error {
	s.m.appended()
	n, err := s.log.append(record{key, value})
	if err != nil {
		return err
	}
	s.index[key] = n
	s.m.indexed()
	live, total := len(s.index), s.log.count()
	if total >= compactRatio*live && total-live >= compactDeadPages*s.log.g.perPage() {
		return s.compact()
	}
	return nil
}

func (s *indexStore) get(key uint64) ([]byte, bool, error) {
	s.m.found()
	n, ok := s.index[key]
	if !ok {
		return nil, false, nil
	}
	r, err := s.log.at(n)
	return r.val, err == nil && r.key == key, err
}

// compact copies the live records, in log order, into a new log and drops the old one. It reads each old
// page once. The index is switched to the new log only after the copy is complete.
func (s *indexStore) compact() error {
	old, next := s.log, &logFile{disk: s.log.disk, alloc: s.log.alloc, g: s.log.g}
	moved := make(map[uint64]int, len(s.index))
	n := 0
	for i := 0; i <= len(old.pages); i++ {
		rs, err := old.page(i)
		if err != nil {
			return err
		}
		for _, r := range rs {
			if s.index[r.key] == n {
				at, err := next.append(r)
				if err != nil {
					return err
				}
				moved[r.key] = at
			}
			n++
		}
	}
	s.log, s.index = next, moved
	s.compactions++
	s.m.compacted()
	return nil
}

func (s *indexStore) settle() error { return s.log.flush() }

func (s *indexStore) stats(o *Outcome) {
	o.PagesKept = len(s.log.pages)
	o.IndexBytes = int64(len(s.index)) * indexEntryBytes
	o.Compactions = s.compactions
}
