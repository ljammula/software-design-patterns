package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeDisk keeps pages in memory with a durable copy and an unsynced buffer; it can fail the Nth operation.
type fakeDisk struct {
	durable map[int64][]byte
	buf     map[int64][]byte
	order   []int64
	ops     int
	failAt  int // the operation number that returns ErrCrashed; 0 never fails
	synced  int
}

func newFakeDisk() *fakeDisk { return &fakeDisk{durable: map[int64][]byte{}, buf: map[int64][]byte{}} }

func (d *fakeDisk) step() error {
	d.ops++
	if d.failAt != 0 && d.ops == d.failAt {
		return sim.ErrCrashed
	}
	return nil
}

func (d *fakeDisk) Write(page int64, data []byte) error {
	if err := d.step(); err != nil {
		return err
	}
	d.buf[page] = slices.Clone(data)
	d.order = append(d.order, page)
	return nil
}

func (d *fakeDisk) Read(page int64) ([]byte, bool, error) {
	if err := d.step(); err != nil {
		return nil, false, err
	}
	if b, ok := d.buf[page]; ok {
		return slices.Clone(b), true, nil
	}
	b, ok := d.durable[page]
	return slices.Clone(b), ok, nil
}

// Durable is a copy of the synced pages.
func (d *fakeDisk) Durable() map[int64][]byte {
	out := map[int64][]byte{}
	for _, p := range sim.SortedKeys(d.durable) {
		out[p] = slices.Clone(d.durable[p])
	}
	return out
}

func (d *fakeDisk) Sync() error {
	if err := d.step(); err != nil {
		return err
	}
	for _, p := range d.order {
		d.durable[p] = d.buf[p]
	}
	d.buf, d.order = map[int64][]byte{}, nil
	d.synced++
	return nil
}

// crash drops every unsynced write, the plain case of the harness's rule.
func (d *fakeDisk) crash() { d.buf, d.order, d.failAt = map[int64][]byte{}, nil, 0 }

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func openStore(t *testing.T, d Disk, m Marker, useLog bool) *store {
	t.Helper()
	s := &store{disk: d, mark: m, useLog: useLog}
	if err := s.open(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFifthKeySplitsTheRootLeaf(t *testing.T) {
	d := newFakeDisk()
	s := openStore(t, d, &fakeMarker{}, false)
	for k := int64(1); k <= maxLeafKeys; k++ {
		if err := s.put(k); err != nil {
			t.Fatal(err)
		}
	}
	if !s.t.pages[s.t.root].leaf {
		t.Fatal("four keys already split the root")
	}
	if err := s.put(5); err != nil {
		t.Fatal(err)
	}
	root := s.t.pages[s.t.root]
	if root.leaf || len(root.kids) != 2 || len(root.keys) != 1 {
		t.Fatalf("root after the fifth key: %+v", *root)
	}
	for k := int64(1); k <= 5; k++ {
		if !s.t.find(k) {
			t.Errorf("key %d not found after the split", k)
		}
	}
}

func TestInnerPagesSplitToo(t *testing.T) {
	d := newFakeDisk()
	s := openStore(t, d, &fakeMarker{}, false)
	for k := int64(1); k <= 60; k++ {
		if err := s.put(k); err != nil {
			t.Fatal(err)
		}
	}
	if depth := depthOf(s.t); depth < 3 {
		t.Fatalf("60 keys at fan-out 4 gave depth %d, want at least 3", depth)
	}
	for k := int64(1); k <= 60; k++ {
		if !s.t.find(k) {
			t.Fatalf("key %d lost", k)
		}
	}
	reloaded := openStore(t, d, &fakeMarker{}, false)
	for k := int64(1); k <= 60; k++ {
		if !reloaded.t.find(k) {
			t.Fatalf("key %d not found after a reload from disk", k)
		}
	}
}

func depthOf(t *tree) int {
	depth := 1
	for id := t.root; !t.pages[id].leaf; id = t.pages[id].kids[0] {
		depth++
	}
	return depth
}

func TestPageCodecRoundTripsAndRejectsDamage(t *testing.T) {
	n := &node{keys: []int64{10, 20, 30}, kids: []int64{4, 5, 6, 7}}
	got, ok := decodeNode(encodeNode(n))
	if !ok || !slices.Equal(got.keys, n.keys) || !slices.Equal(got.kids, n.kids) || got.leaf {
		t.Fatalf("round trip gave %+v, %v", got, ok)
	}
	torn := encodeNode(n)
	for i := pageSize / 2; i < pageSize; i++ {
		torn[i] = 0
	}
	if _, ok := decodeNode(torn); ok {
		t.Fatal("a page with its second half replaced was accepted")
	}
	if _, ok := decodeNode(nil); ok {
		t.Fatal("a missing page decoded")
	}
}

func TestRecordCodecChecksSequenceAndChecksum(t *testing.T) {
	rec := encodeRecord(3, []image{{page: 1, data: encodeNode(&node{leaf: true, keys: []int64{1}})}})
	if ims, ok := decodeRecord(rec, 3); !ok || len(ims) != 1 || ims[0].page != 1 {
		t.Fatalf("round trip: %v %v", ims, ok)
	}
	if _, ok := decodeRecord(rec, 4); ok {
		t.Fatal("a record out of sequence was accepted")
	}
	rec[len(rec)-1] ^= 1
	if _, ok := decodeRecord(rec, 3); ok {
		t.Fatal("a damaged record was accepted")
	}
}

func TestLoggedPutSyncsTheLogBeforeAnyPageChanges(t *testing.T) {
	d := newFakeDisk()
	m := &fakeMarker{}
	s := openStore(t, d, m, true)
	if err := s.put(1); err != nil {
		t.Fatal(err)
	}
	if d.synced != 1 {
		t.Fatalf("syncs %d, want 1 (log) before the pages are written", d.synced)
	}
	if _, ok := d.durable[logBase]; !ok {
		t.Fatal("the log record is not durable")
	}
	if _, ok := d.durable[1]; ok {
		t.Fatal("a data page was durable before any later sync")
	}
	if !slices.Equal(m.tags, []string{"db:intent_logged", "db:pages_written"}) {
		t.Fatalf("marks %v", m.tags)
	}
}

func TestCrashBeforeTheLogSyncLeavesNoHalfSplit(t *testing.T) {
	d := newFakeDisk()
	s := openStore(t, d, &fakeMarker{}, true)
	for k := int64(1); k <= 4; k++ {
		if err := s.put(k); err != nil {
			t.Fatal(err)
		}
	}
	d.failAt = d.ops + 2 // the fifth key's log write goes through, the log sync fails
	if err := s.put(5); err == nil {
		t.Fatal("put survived a failing sync")
	}
	d.crash()
	re := openStore(t, d, &fakeMarker{}, true)
	for k := int64(1); k <= 4; k++ {
		if !re.t.find(k) {
			t.Fatalf("acknowledged key %d lost", k)
		}
	}
}

func TestReplayRestoresPagesLostAfterTheLogSync(t *testing.T) {
	d := newFakeDisk()
	s := openStore(t, d, &fakeMarker{}, true)
	for k := int64(1); k <= 4; k++ {
		if err := s.put(k); err != nil {
			t.Fatal(err)
		}
	}
	d.failAt = d.ops + 4 // log write, log sync, then the first page write fails
	if err := s.put(5); err == nil {
		t.Fatal("put survived a failing page write")
	}
	d.crash()
	m := &fakeMarker{}
	re := openStore(t, d, m, true)
	if !re.t.find(5) || !slices.Contains(m.tags, "db:replayed") {
		t.Fatalf("replay did not restore key 5: marks %v", m.tags)
	}
}

func TestReplayStopsAtADamagedRecord(t *testing.T) {
	d := newFakeDisk()
	s := openStore(t, d, &fakeMarker{}, true)
	for k := int64(1); k <= 3; k++ {
		if err := s.put(k); err != nil {
			t.Fatal(err)
		}
	}
	d.crash()
	d.durable[logBase+2][20] ^= 0xff // the third record is damaged
	re := openStore(t, d, &fakeMarker{}, true)
	if re.logSeq != 2 {
		t.Fatalf("replayed %d records, want 2", re.logSeq)
	}
	if re.t.find(3) || !re.t.find(2) {
		t.Fatal("recovery should keep keys 1 and 2 and drop the damaged record's key 3")
	}
}

func TestUnloggedSplitCrashedHalfWayLeavesAnOrphan(t *testing.T) {
	d := newFakeDisk()
	s := openStore(t, d, &fakeMarker{}, false)
	for k := int64(1); k <= 4; k++ {
		if err := s.put(k); err != nil {
			t.Fatal(err)
		}
	}
	// key 5 splits the root leaf: the old leaf, the new leaf, the new root, the meta page.
	// Let the old leaf and the new leaf reach disk, but not the new root or the meta page.
	d.failAt = d.ops + 3
	if err := s.put(5); err == nil {
		t.Fatal("put survived the failing write")
	}
	for _, p := range d.order {
		d.durable[p] = d.buf[p]
	}
	d.crash()
	var out Outcome
	out.Acked = []int64{1, 2, 3, 4}
	audit(false, d, fakeCounters{}, &out)
	// keys 3 and 4 moved to the new leaf, which no parent points to
	if Correct(out) || out.Found != 2 || out.Orphans != 1 {
		t.Fatalf("half split: %+v, want 2 of 4 keys found and 1 orphan page", out)
	}
}

type fakeCounters struct{}

func (fakeCounters) Get(string) int64 { return 0 }

func TestAuditOnACleanDiskPassesAndCountsOrphans(t *testing.T) {
	d := newFakeDisk()
	s := openStore(t, d, &fakeMarker{}, false)
	var out Outcome
	for k := int64(1); k <= 9; k++ {
		if err := s.put(k); err != nil {
			t.Fatal(err)
		}
		out.Acked = append(out.Acked, k)
	}
	audit(false, d, fakeCounters{}, &out)
	if !Correct(out) {
		t.Fatalf("a clean tree failed the audit: %+v", out)
	}
	d.durable[40] = encodeNode(&node{leaf: true, keys: []int64{99}}) // a page nothing points to
	var out2 Outcome
	out2.Acked = out.Acked
	audit(false, d, fakeCounters{}, &out2)
	if out2.Orphans != 1 || Correct(out2) {
		t.Fatalf("a stray page was not counted: %+v", out2)
	}
}

func TestKeysAreDistinctAndFromTheSeed(t *testing.T) {
	a := Keys(sim.NewWorld(1, sim.Options{}).Stream("workload"), 36)
	b := Keys(sim.NewWorld(1, sim.Options{}).Stream("workload"), 36)
	c := Keys(sim.NewWorld(2, sim.Options{}).Stream("workload"), 36)
	if !slices.Equal(a, b) || slices.Equal(a, c) {
		t.Fatal("keys are not a function of the seed")
	}
	seen := map[int64]bool{}
	for _, k := range a {
		if seen[k] || k < 1 || k > 200 {
			t.Fatalf("bad or repeated key %d", k)
		}
		seen[k] = true
	}
}

func TestSimulatedWorldLogSavesWhatThePageWritesLose(t *testing.T) {
	keys := Keys(sim.NewWorld(exampleSeed, sim.Options{}).Stream("workload"), exampleKeys)
	without, _ := Scenario(exampleSeed, Config{Keys: keys}, []int64{exampleCrashAt}, false)
	if Correct(*without) || without.Found >= len(without.Acked) || without.Orphans == 0 {
		t.Fatalf("without a log: %+v, want lost keys and an orphan page", *without)
	}
	with, w := Scenario(exampleSeed, Config{Log: true, Keys: keys}, []int64{exampleCrashAt}, false)
	if !Correct(*with) || len(with.Acked) == 0 {
		t.Fatalf("with a log: %+v", *with)
	}
	crashes := 0
	for _, e := range w.Log.Events() {
		if e.Kind == sim.KindCrash {
			crashes++
		}
	}
	if crashes != 1 {
		t.Fatalf("crashes: %d", crashes)
	}
}
