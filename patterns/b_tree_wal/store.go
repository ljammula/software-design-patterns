package main

import "slices"

const (
	logBase  = 1000 // log record number n lives on page logBase+n
	maxPages = 64   // data pages are numbered below this; the audit probes each one
)

// Disk is the page store the example needs.
type Disk interface {
	Write(page int64, data []byte) error
	Read(page int64) ([]byte, bool, error)
	Sync() error
}

// report is what reading a tree back from disk found.
type report struct {
	fresh   bool // no meta page: nothing was ever stored
	damaged int  // reachable pages that were missing or failed their checksum
	reach   []int64
}

// loadTree reads the tree from the meta page down. A missing or damaged page is counted and its
// subtree is left out. It returns an error only when the disk does.
func loadTree(d Disk) (*tree, report, error) {
	raw, ok, err := d.Read(metaPage)
	if err != nil {
		return nil, report{}, err
	}
	if !ok {
		return nil, report{fresh: true}, nil
	}
	root, next, good := decodeMeta(raw)
	if !good {
		return nil, report{damaged: 1}, nil
	}
	t := &tree{root: root, next: next, pages: map[int64]*node{}}
	rep := report{reach: []int64{metaPage}}
	err = t.walk(d, root, &rep)
	return t, rep, err
}

func (t *tree) walk(d Disk, id int64, rep *report) error {
	if slices.Contains(rep.reach, id) {
		rep.damaged++ // a page reached twice is a cycle or a shared page, never valid
		return nil
	}
	raw, ok, err := d.Read(id)
	if err != nil {
		return err
	}
	n, good := decodeNode(raw)
	if !ok || !good {
		rep.damaged++
		return nil
	}
	rep.reach = append(rep.reach, id)
	t.pages[id] = n
	for _, kid := range n.kids {
		if err := t.walk(d, kid, rep); err != nil {
			return err
		}
	}
	return nil
}

// store keeps the tree on a disk. With useLog it writes an intent record and syncs it before it
// changes any page, and replays the log when it opens.
type store struct {
	disk   Disk
	mark   Marker
	useLog bool
	t      *tree
	logSeq int64
	broken bool // the tree on disk is damaged and the store will not serve
}

// open recovers: replays the log when there is one, then loads the tree.
func (s *store) open() error {
	s.broken = false
	if s.useLog {
		if err := s.replay(); err != nil {
			return err
		}
	}
	t, rep, err := loadTree(s.disk)
	if err != nil {
		return err
	}
	switch {
	case rep.fresh:
		t = newTree()
	case rep.damaged > 0:
		s.broken = true
	}
	s.t = t
	return nil
}

// replay writes every intact record's page images back, oldest first, and syncs.
// It stops at the first record that is missing, damaged or out of sequence.
func (s *store) replay() error {
	var seq int64
	for ; ; seq++ {
		raw, ok, err := s.disk.Read(logBase + seq)
		if err != nil {
			return err
		}
		images, good := decodeRecord(raw, seq)
		if !ok || !good {
			break
		}
		for _, im := range images {
			if err := s.disk.Write(im.page, im.data); err != nil {
				return err
			}
		}
	}
	s.logSeq = seq
	if seq == 0 {
		return nil
	}
	if err := s.disk.Sync(); err != nil {
		return err
	}
	s.mark.Mark("db", "replayed")
	return nil
}

// put inserts key and makes the change durable. It returns an error when the disk crashed.
func (s *store) put(key int64) error {
	s.t.insert(key)
	ids := s.t.takeDirty()
	if s.useLog {
		return s.commitLogged(ids)
	}
	return s.commitInPlace(ids)
}

// commitInPlace writes each changed page where it lives, then syncs once.
func (s *store) commitInPlace(ids []int64) error {
	if err := s.writePages(ids); err != nil {
		return err
	}
	return s.disk.Sync()
}

// commitLogged logs the full new image of every changed page and syncs; only then does it write the pages.
func (s *store) commitLogged(ids []int64) error {
	images := make([]image, len(ids))
	for i, id := range ids {
		images[i] = image{page: id, data: s.t.image(id)}
	}
	if err := s.disk.Write(logBase+s.logSeq, encodeRecord(s.logSeq, images)); err != nil {
		return err
	}
	if err := s.disk.Sync(); err != nil {
		return err
	}
	s.logSeq++
	s.mark.Mark("db", "intent_logged")
	return s.writePages(ids)
}

func (s *store) writePages(ids []int64) error {
	for _, id := range ids {
		if err := s.disk.Write(id, s.t.image(id)); err != nil {
			return err
		}
	}
	s.mark.Mark("db", "pages_written")
	return nil
}
