package main

import (
	"encoding/binary"
	"errors"
	"sort"
)

const (
	dirPage   = 0 // the page that lists the leaves; the tree keeps a copy in memory
	firstLeaf = 1
	dirEntry  = 16 // a leaf's lowest key and its page number
	lowestKey = 0
)

type leafRef struct {
	low  uint64
	page int64
}

// btree keeps entries in leaf pages changed in place. A put reads its leaf, changes it and writes the whole
// page back; a full leaf splits in two and the directory page is written too.
type btree struct {
	disk  Disk
	g     geometry
	log   *wal
	marks once
	dir   []leafRef
	next  int64
}

func newBTree(d Disk, g geometry, w *wal, m Marker) *btree {
	return &btree{disk: d, g: g, log: w, marks: once{mark: m}, dir: []leafRef{{lowestKey, firstLeaf}}, next: firstLeaf + 1}
}

func (t *btree) leafFor(key uint64) int {
	i := sort.Search(len(t.dir), func(i int) bool { return t.dir[i].low > key })
	return i - 1
}

func (t *btree) readLeaf(page int64) ([]entry, error) {
	raw, ok, err := t.disk.Read(page)
	if err != nil || !ok {
		return nil, err // a leaf never written is empty
	}
	es, good := t.g.decode(raw)
	if !good {
		return nil, errors.New("lsm_tree: unreadable leaf page")
	}
	return es, nil
}

func (t *btree) put(key uint64, value []byte) error {
	if err := t.log.append(key, value); err != nil {
		return err
	}
	at := t.leafFor(key)
	es, err := t.readLeaf(t.dir[at].page)
	if err != nil {
		return err
	}
	es = upsert(es, entry{key, value})
	if len(es) <= t.g.perPage() {
		if t.marks.first(0) {
			t.marks.mark.Mark("tree", "page_rewritten")
		}
		return t.disk.Write(t.dir[at].page, t.g.encode(es))
	}
	return t.split(at, es)
}

// split writes the two halves of an overfull leaf and the directory page.
func (t *btree) split(at int, es []entry) error {
	if t.marks.first(1) {
		t.marks.mark.Mark("tree", "leaf_split")
	}
	mid := len(es) / 2
	right := leafRef{low: es[mid].key, page: t.next}
	t.next++
	t.dir = append(t.dir, leafRef{})
	copy(t.dir[at+2:], t.dir[at+1:])
	t.dir[at+1] = right
	if len(t.dir)*dirEntry+pageHeader > t.g.pageBytes {
		return errors.New("lsm_tree: the directory page is full")
	}
	for _, w := range []struct {
		page int64
		es   []entry
	}{{t.dir[at].page, es[:mid]}, {right.page, es[mid:]}} {
		if err := t.disk.Write(w.page, t.g.encode(w.es)); err != nil {
			return err
		}
	}
	return t.disk.Write(dirPage, t.encodeDir())
}

func (t *btree) encodeDir() []byte {
	b := make([]byte, t.g.pageBytes)
	binary.BigEndian.PutUint32(b, uint32(len(t.dir)))
	for i, r := range t.dir {
		binary.BigEndian.PutUint64(b[pageHeader+i*dirEntry:], r.low)
		binary.BigEndian.PutUint64(b[pageHeader+i*dirEntry+8:], uint64(r.page))
	}
	return b
}

// get reads the one leaf that can hold the key; the directory is in memory.
func (t *btree) get(key uint64) ([]byte, bool, error) {
	es, err := t.readLeaf(t.dir[t.leafFor(key)].page)
	if err != nil {
		return nil, false, err
	}
	if i, ok := find(es, key); ok {
		return es[i].val, true, nil
	}
	return nil, false, nil
}

func (t *btree) settle() error { return t.disk.Sync() }

func (t *btree) stats(*Outcome) {}
