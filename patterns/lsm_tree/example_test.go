package main

import (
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

func smallConfig(lsm bool, puts, lookups []uint64) Config {
	// pages hold (128-4)/(8+8) = 7 entries; the memtable holds 3 keys
	return Config{LSM: lsm, PageBytes: 128, ValueBytes: 8, MemtableKeys: 3, Work: Workload{Puts: puts, Lookups: lookups}}
}

func TestPageRoundTripPadsToThePageSize(t *testing.T) {
	g := geometry{pageBytes: 128, valueBytes: 8}
	in := []entry{{1, makeValue(1, 0, 8)}, {9, makeValue(9, 1, 8)}}
	raw := g.encode(in)
	out, ok := g.decode(raw)
	if len(raw) != 128 || !ok || len(out) != 2 || out[1].key != 9 || !slices.Equal(out[1].val, in[1].val) {
		t.Fatalf("len %d, ok %v, out %+v", len(raw), ok, out)
	}
	if _, ok := g.decode(raw[:10]); ok {
		t.Error("a truncated page decoded")
	}
}

func TestMergeNewerKeepsTheNewestEntryOfEachKey(t *testing.T) {
	older := []entry{{1, []byte("a")}, {3, []byte("b")}}
	newer := []entry{{3, []byte("c")}, {4, []byte("d")}}
	got := mergeNewer(older, newer)
	keys, vals := []uint64{}, ""
	for _, e := range got {
		keys, vals = append(keys, e.key), vals+string(e.val)
	}
	if !slices.Equal(keys, []uint64{1, 3, 4}) || vals != "acd" {
		t.Fatalf("keys %v, values %q", keys, vals)
	}
}

func TestBothStructuresReturnTheLastValuePut(t *testing.T) {
	puts := []uint64{5, 3, 9, 3, 7, 1, 5, 8, 2, 6, 4, 3, 9, 9, 1, 10, 11, 12, 5, 5}
	for _, lsm := range []bool{false, true} {
		out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(lsm, puts, puts))
		if err != nil || out.Wrong != 0 || out.Lookups != len(puts) {
			t.Fatalf("lsm=%v: %+v, %v", lsm, out, err)
		}
	}
}

func TestALostPageShowsAsAWrongLookup(t *testing.T) {
	d := newFakeDisk()
	d.lose = func(page int64) bool { return page == firstLeaf }
	puts := []uint64{1, 2, 3}
	out, err := Run(d, &fakeMarker{}, smallConfig(false, puts, puts))
	if err != nil {
		t.Fatal(err)
	}
	if out.Wrong == 0 {
		t.Fatal("a page that returned nothing did not count as a wrong lookup")
	}
}

func TestBTreeRewritesOneWholePagePerPutAndLogsFirst(t *testing.T) {
	d := newFakeDisk()
	if _, err := Run(d, &fakeMarker{}, smallConfig(false, []uint64{1, 2, 3}, []uint64{1})); err != nil {
		t.Fatal(err)
	}
	var pageWrites, logWrites int
	for _, p := range d.writes {
		if p >= logBase {
			logWrites++
		} else {
			pageWrites++
		}
	}
	if pageWrites != 3 || logWrites != 3 || d.writes[0] < logBase {
		t.Fatalf("page writes %d, log writes %d, first write page %d", pageWrites, logWrites, d.writes[0])
	}
	for _, p := range d.writes {
		if p < logBase && len(d.pages[p]) != 128 {
			t.Fatalf("page %d is %d bytes, want the whole page", p, len(d.pages[p]))
		}
	}
}

func TestBTreeSplitsAFullLeafAndStillFindsEveryKey(t *testing.T) {
	var puts []uint64
	for k := uint64(1); k <= 30; k++ {
		puts = append(puts, k)
	}
	out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(false, puts, puts))
	if err != nil || out.Wrong != 0 {
		t.Fatalf("%+v, %v", out, err)
	}
	if out.LookupReads != int64(len(puts)) {
		t.Fatalf("lookup reads %d, want one per lookup", out.LookupReads)
	}
}

func TestBTreeReportsAFullDirectoryPage(t *testing.T) {
	var puts []uint64
	for k := uint64(1); k <= 40; k++ {
		puts = append(puts, k)
	}
	cfg := smallConfig(false, puts, puts[:1])
	cfg.PageBytes = 4 + 2*16 // two entries per page; a directory of 2 leaves fills it
	if _, err := Run(newFakeDisk(), &fakeMarker{}, cfg); err == nil {
		t.Fatal("a directory that cannot fit its page was accepted")
	}
}

func TestMemtableIsWrittenWhenItHoldsItsKeysAndNeverBefore(t *testing.T) {
	d := newFakeDisk()
	l := newLSM(d, geometry{128, 8}, &wal{disk: d, valueBytes: 8}, &fakeMarker{}, 3)
	for k := uint64(1); k <= 2; k++ {
		if err := l.put(k, makeValue(k, 0, 8)); err != nil {
			t.Fatal(err)
		}
	}
	if len(l.tiers) != 0 {
		t.Fatal("the memtable was written before it held 3 keys")
	}
	if err := l.put(2, makeValue(2, 1, 8)); err != nil || len(l.tiers) != 0 {
		t.Fatalf("an overwrite filled the memtable: %v", err)
	}
	if err := l.put(3, makeValue(3, 2, 8)); err != nil || len(l.tiers) != 1 || len(l.tiers[0]) != 1 || len(l.mem) != 0 {
		t.Fatalf("tiers %+v, memtable %d, %v", l.tiers, len(l.mem), err)
	}
}

func TestFourRunsMergeIntoOneAndOlderEntriesLose(t *testing.T) {
	d := newFakeDisk()
	l := newLSM(d, geometry{128, 8}, &wal{disk: d, valueBytes: 8}, &fakeMarker{}, 3)
	n := 0
	for flush := 0; flush < 4; flush++ {
		for _, k := range []uint64{1, 2 + uint64(flush)*10, 3 + uint64(flush)*10} {
			if err := l.put(k, makeValue(k, n, 8)); err != nil {
				t.Fatal(err)
			}
			n++
		}
	}
	if l.merges != 1 || len(l.tiers[0]) != 0 || len(l.tiers[1]) != 1 {
		t.Fatalf("merges %d, tiers %+v", l.merges, l.tiers)
	}
	got, ok, err := l.get(1) // key 1 was put in every flush; the last put is number 9
	if err != nil || !ok || !slices.Equal(got, makeValue(1, 9, 8)) {
		t.Fatalf("key 1: %v %v %v", got, ok, err)
	}
}

func TestLSMNeverRewritesARunPageOnceWritten(t *testing.T) {
	d := newFakeDisk()
	var puts []uint64
	for i := uint64(0); i < 200; i++ {
		puts = append(puts, 1+(i*37)%50)
	}
	if _, err := Run(d, &fakeMarker{}, smallConfig(true, puts, puts[:5])); err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for _, p := range d.writes {
		if p >= manifestBase && p < logBase {
			continue // the manifest is rewritten at each flush and merge
		}
		if seen[p] {
			t.Fatalf("page %d written twice", p)
		}
		seen[p] = true
	}
}

func TestLookupOfAKeyInAnOlderRunReadsMorePages(t *testing.T) {
	d := newFakeDisk()
	// key 1 goes into the first run; the later runs start above it, so their ranges rule it out
	puts := []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9}
	out, err := Run(d, &fakeMarker{}, smallConfig(true, puts, []uint64{1}))
	if err != nil || out.Wrong != 0 {
		t.Fatalf("%+v, %v", out, err)
	}
	if out.LookupReads != 1 { // ranges let the lookup skip runs that cannot hold key 1
		t.Fatalf("lookup reads %d", out.LookupReads)
	}
	overlap := []uint64{5, 20, 30, 1, 21, 31, 2, 22, 32}
	out, _ = Run(newFakeDisk(), &fakeMarker{}, smallConfig(true, overlap, []uint64{5}))
	if out.LookupReads != 3 {
		t.Fatalf("lookup reads %d, want one read in each of the three runs, since "+
			"each range covers key 5", out.LookupReads)
	}
}

func TestEveryPutIsLoggedBeforeItIsAcknowledged(t *testing.T) {
	for _, lsm := range []bool{false, true} {
		d := newFakeDisk()
		if _, err := Run(d, &fakeMarker{}, smallConfig(lsm, []uint64{1, 2, 3, 4}, []uint64{1})); err != nil {
			t.Fatal(err)
		}
		if got := len(slices.DeleteFunc(slices.Clone(d.writes), func(p int64) bool { return p < logBase })); got != 4 {
			t.Errorf("lsm=%v: %d log records for 4 puts", lsm, got)
		}
		if d.syncs < 4 {
			t.Errorf("lsm=%v: %d syncs for 4 puts", lsm, d.syncs)
		}
	}
}

func TestConfigIsValidated(t *testing.T) {
	good := smallConfig(true, []uint64{1}, []uint64{1})
	mutate := []func(*Config){
		func(c *Config) { c.ValueBytes = 0 },
		func(c *Config) { c.PageBytes = 20 },
		func(c *Config) { c.MemtableKeys = 0 },
		func(c *Config) { c.Work.Puts = nil },
		func(c *Config) { c.Work.Lookups = nil },
		func(c *Config) { c.Work.Puts = []uint64{0} },
	}
	for i, m := range mutate {
		c := good
		m(&c)
		if _, err := Run(newFakeDisk(), &fakeMarker{}, c); err == nil {
			t.Errorf("config %d was accepted", i)
		}
	}
}

func TestMarksNameTheStages(t *testing.T) {
	m := &fakeMarker{}
	var puts []uint64
	for k := uint64(1); k <= 30; k++ {
		puts = append(puts, k)
	}
	if _, err := Run(newFakeDisk(), m, smallConfig(true, puts, puts[:2])); err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"tree:run_flushed", "tree:runs_merged", "client:key_found"} {
		if n := slices.Index(m.tags, tag); n < 0 || slices.Index(m.tags[n+1:], tag) >= 0 {
			t.Errorf("%s appears %v", tag, m.tags)
		}
	}
}

func TestDrawLookupsAreKeysThatWerePut(t *testing.T) {
	for seed := uint64(1); seed <= 50; seed++ {
		w := Draw(sim.NewWorld(seed, sim.Options{}).Stream("workload"), 100, 300, 40)
		in := map[uint64]bool{}
		for _, k := range w.Puts {
			in[k] = true
			if k < 1 || k > 100 {
				t.Fatalf("seed %d: key %d out of range", seed, k)
			}
		}
		for _, k := range w.Lookups {
			if !in[k] {
				t.Fatalf("seed %d: lookup %d was never put", seed, k)
			}
		}
	}
}

func TestSimulatedWorldLSMWritesFarLessAndReadsMore(t *testing.T) {
	run := func(lsm bool) Outcome {
		w := sim.NewWorld(exampleSeed, sim.Options{})
		cfg := Config{LSM: lsm, PageBytes: examplePage, ValueBytes: exampleValue, MemtableKeys: exampleMemtable,
			Work: Draw(w.Stream("workload"), exampleKeyspace, examplePuts, exampleLookups)}
		out, err := Run(w.Disk("tree"), w.Log, cfg)
		if err != nil || out.Wrong != 0 {
			t.Fatalf("lsm=%v: %+v, %v", lsm, out, err)
		}
		return out
	}
	tree, lsm := run(false), run(true)
	if PerThousandStored(lsm)*10 >= PerThousandStored(tree) {
		t.Errorf("bytes per 1000 stored: lsm %d, b-tree %d", PerThousandStored(lsm), PerThousandStored(tree))
	}
	if lsm.LookupReads <= tree.LookupReads {
		t.Errorf("lookup reads: lsm %d, b-tree %d", lsm.LookupReads, tree.LookupReads)
	}
	if lsm.Merges == 0 || lsm.Runs == 0 {
		t.Errorf("no merging happened: %+v", lsm)
	}
}

func TestManifestIsWrittenAndSyncedAtEachFlushAndMerge(t *testing.T) {
	d := newFakeDisk()
	var puts []uint64
	for k := uint64(1); k <= 12; k++ { // four flushes of three keys: three flushes, then the fourth triggers a merge
		puts = append(puts, k)
	}
	out, err := Run(d, &fakeMarker{}, smallConfig(true, puts, puts[:1]))
	if err != nil {
		t.Fatal(err)
	}
	manifests := 0
	for _, p := range d.writes {
		if p == manifestBase {
			manifests++
		}
	}
	if want := 4 + out.Merges; manifests != want {
		t.Fatalf("manifest writes %d, want %d (4 flushes and %d merges)", manifests, want, out.Merges)
	}
	if len(d.pages[manifestBase]) != 128 {
		t.Fatalf("manifest is %d bytes, want a whole page", len(d.pages[manifestBase]))
	}
}
