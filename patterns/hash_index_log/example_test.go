package main

import (
	"bytes"
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type fakeDisk struct {
	pages  map[int64][]byte
	reads  []int64
	writes []int64
	syncs  int
	// lose hides a page from reads once it has been written, to model a store that drops a write
	lose func(page int64) bool
}

func newFakeDisk() *fakeDisk { return &fakeDisk{pages: map[int64][]byte{}} }

func (d *fakeDisk) Write(page int64, data []byte) error {
	d.writes = append(d.writes, page)
	d.pages[page] = append([]byte(nil), data...)
	return nil
}

func (d *fakeDisk) Read(page int64) ([]byte, bool, error) {
	d.reads = append(d.reads, page)
	if d.lose != nil && d.lose(page) {
		return nil, false, nil
	}
	data, ok := d.pages[page]
	return data, ok, nil
}

func (d *fakeDisk) Sync() error { d.syncs++; return nil }

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

// smallConfig has pages of three records.
func smallConfig(indexed bool, puts, lookups []uint64) Config {
	return Config{Indexed: indexed, PageBytes: 3 * recordBytes, Work: Workload{Puts: puts, Lookups: lookups}}
}

func TestPageRoundTripStopsAtTheFirstEmptySlot(t *testing.T) {
	g := geometry{pageBytes: 3 * recordBytes}
	in := []record{{1, makeValue(1, 0)}, {9, makeValue(9, 1)}}
	raw := g.encode(in)
	out := g.decode(raw)
	if len(raw) != 3*recordBytes || len(out) != 2 || out[1].key != 9 || !bytes.Equal(out[1].val, in[1].val) {
		t.Fatalf("len %d, out %+v", len(raw), out)
	}
	if got := g.decode(raw[:recordBytes+5]); len(got) != 1 {
		t.Errorf("a truncated page decoded %d records", len(got))
	}
}

func TestBothStoresReturnTheLastValuePut(t *testing.T) {
	puts := []uint64{5, 3, 9, 3, 7, 1, 5, 8, 2, 6, 4, 3, 9, 9, 1, 10, 11, 12, 5, 5}
	for _, indexed := range []bool{false, true} {
		out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(indexed, puts, puts))
		if err != nil || out.Wrong != 0 || out.Lookups != len(puts) {
			t.Fatalf("indexed=%v: %+v, %v", indexed, out, err)
		}
	}
}

func TestAPageThatReturnsNothingShowsAsAWrongLookup(t *testing.T) {
	for _, indexed := range []bool{false, true} {
		d := newFakeDisk()
		d.lose = func(int64) bool { return true }
		puts := []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9}
		out, err := Run(d, &fakeMarker{}, smallConfig(indexed, puts, []uint64{1}))
		if err != nil || out.Wrong == 0 {
			t.Fatalf("indexed=%v: lost pages did not show: %+v, %v", indexed, out, err)
		}
	}
}

func TestTheBareLogReadsBackFromItsEndAndStopsAtTheKey(t *testing.T) {
	var puts []uint64
	for k := uint64(1); k <= 12; k++ { // four pages of three records
		puts = append(puts, k)
	}
	out, _ := Run(newFakeDisk(), &fakeMarker{}, smallConfig(false, puts, []uint64{12}))
	if out.LookupReads != 1 {
		t.Fatalf("the newest key took %d reads, want 1", out.LookupReads)
	}
	out, _ = Run(newFakeDisk(), &fakeMarker{}, smallConfig(false, puts, []uint64{1}))
	if out.LookupReads != 4 {
		t.Fatalf("the oldest key took %d reads, want 4", out.LookupReads)
	}
}

func TestAnIndexedLookupReadsOnePageWhateverTheLogSize(t *testing.T) {
	var puts []uint64
	for k := uint64(1); k <= 60; k++ {
		puts = append(puts, k)
	}
	out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(true, puts, []uint64{1, 30, 60}))
	if err != nil || out.Wrong != 0 || out.LookupReads != 3 {
		t.Fatalf("%+v, %v", out, err)
	}
	if out.IndexBytes != 60*indexEntryBytes {
		t.Errorf("index bytes %d, want %d", out.IndexBytes, 60*indexEntryBytes)
	}
}

func TestCompactionKeepsOnlyTheNewestRecordOfEachKey(t *testing.T) {
	d := newFakeDisk()
	s := newIndexStore(d, geometry{pageBytes: 3 * recordBytes}, &marks{mark: &fakeMarker{}})
	n := 0
	for round := 0; round < 12; round++ { // 12 rounds of 2 keys: 24 records, 2 live
		for _, k := range []uint64{1, 2} {
			if err := s.put(k, makeValue(k, n)); err != nil {
				t.Fatal(err)
			}
			n++
		}
	}
	if s.compactions == 0 {
		t.Fatal("the log was never compacted")
	}
	if s.log.count() >= 24 {
		t.Fatalf("the log still holds %d records", s.log.count())
	}
	for _, k := range []uint64{1, 2} {
		got, ok, err := s.get(k)
		if err != nil || !ok || !bytes.Equal(got, makeValue(k, 22+int(k)-1)) {
			t.Fatalf("key %d: %v %v %v", k, got, ok, err)
		}
	}
}

func TestCompactionNeverRewritesAPageAndReusesNoPageNumber(t *testing.T) {
	d := newFakeDisk()
	var puts []uint64
	for i := uint64(0); i < 200; i++ {
		puts = append(puts, 1+(i*7)%5)
	}
	out, err := Run(d, &fakeMarker{}, smallConfig(true, puts, []uint64{1, 2}))
	if err != nil || out.Compactions == 0 || out.Wrong != 0 {
		t.Fatalf("%+v, %v", out, err)
	}
	seen := map[int64]bool{}
	for _, p := range d.writes {
		if seen[p] {
			t.Fatalf("page %d written twice", p)
		}
		seen[p] = true
	}
}

func TestEveryFullPageIsSyncedWhenItIsWritten(t *testing.T) {
	d := newFakeDisk()
	var puts []uint64
	for k := uint64(1); k <= 9; k++ {
		puts = append(puts, k)
	}
	if _, err := Run(d, &fakeMarker{}, smallConfig(false, puts, puts[:1])); err != nil {
		t.Fatal(err)
	}
	if len(d.writes) != 3 || d.syncs != 3 {
		t.Fatalf("writes %d, syncs %d, want 3 and 3 for 9 records in pages of 3", len(d.writes), d.syncs)
	}
}

func TestConfigIsValidated(t *testing.T) {
	good := smallConfig(true, []uint64{1}, []uint64{1})
	mutate := []func(*Config){
		func(c *Config) { c.PageBytes = recordBytes - 1 },
		func(c *Config) { c.Work.Puts = nil },
		func(c *Config) { c.Work.Lookups = nil },
		func(c *Config) { c.Work.Puts = []uint64{0} },
		func(c *Config) { c.Work.Lookups = []uint64{0} },
	}
	for i, m := range mutate {
		c := good
		m(&c)
		if _, err := Run(newFakeDisk(), &fakeMarker{}, c); err == nil {
			t.Errorf("config %d was accepted", i)
		}
	}
}

func TestMarksNameTheStagesOnceEach(t *testing.T) {
	var puts []uint64
	for k := uint64(1); k <= 30; k++ {
		puts = append(puts, k%4+1)
	}
	for _, c := range []struct {
		indexed bool
		tags    []string
	}{
		{false, []string{"store:record_appended", "client:log_scanned"}},
		{true, []string{"store:record_appended", "store:index_updated", "store:log_compacted", "client:index_hit"}},
	} {
		m := &fakeMarker{}
		if _, err := Run(newFakeDisk(), m, smallConfig(c.indexed, puts, puts[:2])); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(m.tags, c.tags) {
			t.Errorf("indexed=%v: marks %v, want %v", c.indexed, m.tags, c.tags)
		}
	}
}

func TestDrawCoversEveryKeyAndLookupsAreInRange(t *testing.T) {
	for seed := uint64(1); seed <= 50; seed++ {
		w, err := Draw(sim.NewWorld(seed, sim.Options{}).Stream("workload"), 40, 120, 30)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[uint64]bool{}
		for _, k := range w.Puts {
			seen[k] = true
		}
		if len(seen) != 40 {
			t.Fatalf("seed %d: %d distinct keys put, want 40", seed, len(seen))
		}
		for _, k := range w.Lookups {
			if !seen[k] {
				t.Fatalf("seed %d: lookup %d was never put", seed, k)
			}
		}
	}
}

func TestSimulatedWorldIndexReadsOnePagePerLookupAndHoldsMemory(t *testing.T) {
	run := func(indexed bool) Outcome {
		w := sim.NewWorld(exampleSeed, sim.Options{})
		work, err := Draw(w.Stream("workload"), exampleKeys, examplePuts, exampleLookups)
		if err != nil {
			t.Fatal(err)
		}
		cfg := Config{Indexed: indexed, PageBytes: examplePage, Work: work}
		out, err := Run(w.Disk("log"), w.Log, cfg)
		if err != nil || out.Wrong != 0 {
			t.Fatalf("indexed=%v: %+v, %v", indexed, out, err)
		}
		return out
	}
	bare, indexed := run(false), run(true)
	if indexed.LookupReads != int64(exampleLookups) {
		t.Errorf("indexed lookups read %d pages, want one each", indexed.LookupReads)
	}
	if bare.LookupReads < 10*indexed.LookupReads {
		t.Errorf("reads: bare %d, indexed %d", bare.LookupReads, indexed.LookupReads)
	}
	if bare.IndexBytes != 0 || indexed.IndexBytes != exampleKeys*indexEntryBytes {
		t.Errorf("index bytes: bare %d, indexed %d", bare.IndexBytes, indexed.IndexBytes)
	}
	if indexed.Compactions == 0 || indexed.PagesKept >= bare.PagesKept {
		t.Errorf("compaction did not shorten the log: %+v vs %+v", indexed, bare)
	}
}

func TestDrawRejectsFewerPutsThanKeysAndEmptyInput(t *testing.T) {
	r := func() *sim.Rand { return sim.NewWorld(1, sim.Options{}).Stream("workload") }
	for _, c := range [][3]int{{10, 9, 5}, {0, 5, 5}, {5, 5, 0}} {
		if _, err := Draw(r(), c[0], c[1], c[2]); err == nil {
			t.Errorf("Draw%v was accepted", c)
		}
	}
	if _, err := Draw(r(), 10, 10, 1); err != nil {
		t.Errorf("puts equal to keys was refused: %v", err)
	}
}

func TestCompactionReadsAreCountedApartFromLookupReads(t *testing.T) {
	var puts []uint64
	for i := uint64(0); i < 200; i++ {
		puts = append(puts, 1+(i*7)%5)
	}
	indexed, _ := Run(newFakeDisk(), &fakeMarker{}, smallConfig(true, puts, []uint64{1, 2}))
	bare, _ := Run(newFakeDisk(), &fakeMarker{}, smallConfig(false, puts, []uint64{1, 2}))
	if indexed.CompactReads == 0 || bare.CompactReads != 0 || indexed.LookupReads != 2 {
		t.Fatalf("indexed %+v, bare %+v", indexed, bare)
	}
	if indexed.PagesWritten <= indexed.PagesKept {
		t.Errorf("pages written %d should exceed live pages %d after compaction", indexed.PagesWritten, indexed.PagesKept)
	}
}
