package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeDisk is a page map that records every read and write.
type fakeDisk struct {
	pages     map[int64][]byte
	reads     []int64
	writes    []int64
	dropWrite func(page int64, data []byte) bool // such a write is silently lost
}

func newFakeDisk() *fakeDisk { return &fakeDisk{pages: map[int64][]byte{}} }

func (d *fakeDisk) Write(page int64, data []byte) error {
	d.writes = append(d.writes, page)
	if d.dropWrite != nil && d.dropWrite(page, data) {
		return nil
	}
	d.pages[page] = append([]byte(nil), data...)
	return nil
}

func (d *fakeDisk) Read(page int64) ([]byte, bool, error) {
	d.reads = append(d.reads, page)
	data, ok := d.pages[page]
	return data, ok, nil
}

func (d *fakeDisk) Sync() error { return nil }

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

// work is a small register: three singers, nine entries (singer = entry mod 3), views at fixed starts.
func work(starts ...int) Workload {
	owner := make([]int, 9)
	for i := range owner {
		owner[i] = i % 3
	}
	return Workload{Singers: 3, Owner: owner, Starts: starts, Renamed: 1}
}

func TestPageWithoutCopyReadsEachDistinctSingerOnce(t *testing.T) {
	d := newFakeDisk()
	// entries 0..3 belong to singers 0,1,2,0: three distinct singers on the page
	out, err := Run(d, &fakeMarker{}, Config{Work: work(0)})
	if err != nil {
		t.Fatal(err)
	}
	if out.NameLookups != 3 || out.ViewReads != 4+3 {
		t.Fatalf("lookups %d, view reads %d, want 3 and 7", out.NameLookups, out.ViewReads)
	}
}

func TestPageWithCopyReadsOnlyTheEntries(t *testing.T) {
	out, err := Run(newFakeDisk(), &fakeMarker{}, Config{Copy: true, Work: work(0, 3)})
	if err != nil {
		t.Fatal(err)
	}
	if out.NameLookups != 0 || out.ViewReads != 8 {
		t.Fatalf("lookups %d, view reads %d, want 0 and 8", out.NameLookups, out.ViewReads)
	}
}

func TestRenameRewritesExactlyTheEntriesOfTheSinger(t *testing.T) {
	d := newFakeDisk()
	out, err := Run(d, &fakeMarker{}, Config{Copy: true, Work: work(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	// singer 1 owns entries 1, 4 and 7: one index read, three entry reads, the singer page and three entries written
	if out.Copies != 3 || out.RenameReads != 4 || out.RenameWrites != 4 {
		t.Fatalf("copies %d, rename reads %d, writes %d", out.Copies, out.RenameReads, out.RenameWrites)
	}
	for _, id := range []int64{1, 4, 7} {
		if !strings.Contains(string(d.pages[entryBase+id]), newName(1)) {
			t.Errorf("entry %d still holds the old name", id)
		}
	}
	if strings.Contains(string(d.pages[entryBase+0]), newName(1)) {
		t.Error("an entry of another singer was rewritten")
	}
}

func TestRenameWithoutCopyWritesOneSingerPage(t *testing.T) {
	out, err := Run(newFakeDisk(), &fakeMarker{}, Config{Work: work(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if out.RenameReads != 0 || out.RenameWrites != 1 || out.Copies != 0 {
		t.Fatalf("%+v", out)
	}
}

func TestPagesShowNoWrongNameInEitherArm(t *testing.T) {
	for _, copyName := range []bool{false, true} {
		out, err := Run(newFakeDisk(), &fakeMarker{}, Config{Copy: copyName, Work: work(0, 1, 2, 3, 4, 5)})
		if err != nil || out.Stale != 0 {
			t.Fatalf("copy=%v: %+v, %v", copyName, out, err)
		}
	}
}

func TestALostCopyShowsAsAWrongName(t *testing.T) {
	d := newFakeDisk()
	d.dropWrite = func(page int64, data []byte) bool {
		return page == entryBase+4 && strings.Contains(string(data), newName(1)) // the rewrite of entry 4 is lost
	}
	out, err := Run(d, &fakeMarker{}, Config{Copy: true, Work: work(0, 4, 4)})
	if err != nil {
		t.Fatal(err)
	}
	if out.Stale == 0 {
		t.Fatal("an entry kept the old name after the rename, but no page showed " +
			"it as wrong")
	}
}

func TestViewsBeforeTheRenameShowTheOldName(t *testing.T) {
	// views 0 and 1 come before the rename (4 views: the rename is at index 2); entry 4 belongs to the renamed singer 1
	d := newFakeDisk()
	out, err := Run(d, &fakeMarker{}, Config{Copy: true, Work: work(4, 4, 4, 4)})
	if err != nil || out.Stale != 0 {
		t.Fatalf("%+v, %v", out, err)
	}
}

func TestMarksAppearOncePerStage(t *testing.T) {
	m := &fakeMarker{}
	if _, err := Run(newFakeDisk(), m, Config{Copy: true, Work: work(0, 3, 5, 0)}); err != nil {
		t.Fatal(err)
	}
	want := []string{"register:entries_read", "client:renamed", "register:copies_rewritten"}
	if !slices.Equal(m.tags, want) {
		t.Fatalf("tags %v, want %v", m.tags, want)
	}
	m = &fakeMarker{}
	if _, err := Run(newFakeDisk(), m, Config{Work: work(0, 3)}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.tags, "register:names_looked_up") || slices.Contains(m.tags, "register:copies_rewritten") {
		t.Fatalf("tags %v", m.tags)
	}
}

func TestConfigIsValidated(t *testing.T) {
	bad := []Workload{
		{Singers: 0, Owner: make([]int, 9), Starts: []int{0}},
		{Singers: 9, Owner: make([]int, 9), Starts: []int{0}},
		{Singers: 3, Owner: make([]int, 2), Starts: []int{0}},
		{Singers: 3, Owner: make([]int, 9)},
		{Singers: 3, Owner: make([]int, 9), Starts: []int{0}, Renamed: 3},
		{Singers: 3, Owner: []int{0, 1, 2, 3, 0, 0, 0, 0, 0}, Starts: []int{0}},
		{Singers: 3, Owner: make([]int, 9), Starts: []int{6}},
	}
	for i, w := range bad {
		if _, err := Run(newFakeDisk(), &fakeMarker{}, Config{Work: w}); err == nil {
			t.Errorf("workload %d was accepted", i)
		}
	}
}

func TestDrawGivesEverySingerAnEntryAndStaysInRange(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		w := Draw(sim.NewWorld(seed, sim.Options{}).Stream("workload"), 6, 300, 50)
		count := make([]int, 6)
		for _, o := range w.Owner {
			count[o]++
		}
		if slices.Contains(count, 0) || w.Renamed < 0 || w.Renamed >= 6 {
			t.Fatalf("seed %d: counts %v, renamed %d", seed, count, w.Renamed)
		}
		if err := (Config{Work: w}).validate(); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
	}
}

func TestSimulatedWorldTheCopyWinsOnManyViewsAndLosesOnFew(t *testing.T) {
	total := func(copyName bool, views int) int64 {
		w := sim.NewWorld(exampleSeed, sim.Options{})
		work := Draw(w.Stream("workload"), exampleSingers, exampleEntries, views)
		out, err := Run(w.Disk("register"), w.Log, Config{Copy: copyName, Work: work})
		if err != nil || out.Stale != 0 {
			t.Fatalf("copy=%v views=%d: %+v, %v", copyName, views, out, err)
		}
		return out.Ops()
	}
	if total(true, 1000) >= total(false, 1000) {
		t.Error("with 1000 views the copy should cost fewer operations")
	}
	if total(true, 10) <= total(false, 10) {
		t.Error("with 10 views the copy should cost more operations")
	}
}
