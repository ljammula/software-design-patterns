package main

import "slices"

// quiet drops marks, so the closing recovery does not show up as a stage.
type quiet struct{}

func (quiet) Mark(string, string) {}

// memDisk is a disk held in memory that never fails: the audit recovers on a copy of what is durable.
type memDisk struct{ pages map[int64][]byte }

func (m *memDisk) Write(page int64, data []byte) error {
	m.pages[page] = slices.Clone(data)
	return nil
}

func (m *memDisk) Read(page int64) ([]byte, bool, error) {
	data, ok := m.pages[page]
	return slices.Clone(data), ok, nil
}

func (m *memDisk) Sync() error { return nil }

// audit stands for one last restart after a power cut: it recovers on a fault-free copy of the durable
// pages and checks what the client was told. No fault scheduled for the live disk can reach it.
func audit(useLog bool, snap Durable, counters Counters, out *Outcome) {
	out.BytesWritten, out.Syncs = counters.Get("disk_bytes_written"), counters.Get("disk_syncs")
	disk := &memDisk{pages: snap.Durable()}
	if useLog {
		if err := (&store{disk: disk, mark: quiet{}, useLog: true}).replay(); err != nil {
			return
		}
	}
	t, rep, err := loadTree(disk)
	if err != nil {
		return
	}
	if t == nil {
		t = &tree{pages: map[int64]*node{}}
	}
	for _, k := range out.Acked {
		if t.find(k) {
			out.Found++
		}
	}
	out.Damaged = int64(rep.damaged)
	for id := int64(1); id < maxPages; id++ {
		if _, ok, _ := disk.Read(id); ok && !slices.Contains(rep.reach, id) {
			out.Orphans++
		}
	}
	out.Audited = true
}
