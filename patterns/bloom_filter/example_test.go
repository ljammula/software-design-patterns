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

// smallConfig has pages of three records and two runs of five keys: run 0 is the newest.
func smallConfig(bloom bool, lookups ...uint64) Config {
	return Config{
		Bloom: bloom, BitsPerKey: 10, PageBytes: 3 * recordBytes,
		Work: Workload{Runs: [][]uint64{{10, 20, 30, 40, 50}, {11, 21, 31, 41, 51}}, Lookups: lookups},
	}
}

func TestAFilterNeverSaysNoForAKeyItHolds(t *testing.T) {
	for bits := 1; bits <= 16; bits++ {
		var keys []uint64
		for i := uint64(1); i <= 500; i++ {
			keys = append(keys, i*7919)
		}
		f := newFilter(keys, bits, 3)
		for _, k := range keys {
			if !f.maybe(k) {
				t.Fatalf("%d bits: false negative for %d", bits, k)
			}
		}
	}
}

func TestAFilterOfTenBitsAnswersMaybeForAboutOneEmptyKeyInAHundred(t *testing.T) {
	var keys []uint64
	for i := uint64(1); i <= 2000; i++ {
		keys = append(keys, i*2) // even keys are stored
	}
	f := newFilter(keys, 10, 1)
	maybe := 0
	for i := uint64(0); i < 20000; i++ {
		if f.maybe(i*2 + 1) { // odd keys never were
			maybe++
		}
	}
	// 10 bits and 7 hash functions: about 8 in a thousand; the bound is loose, the point is that it is small and not zero
	if maybe == 0 || maybe > 20000/50 {
		t.Fatalf("%d wrong maybes in 20000", maybe)
	}
}

func TestMoreBitsGiveFewerWrongMaybes(t *testing.T) {
	var keys []uint64
	for i := uint64(1); i <= 1000; i++ {
		keys = append(keys, i*2)
	}
	count := func(bits int) int {
		f, n := newFilter(keys, bits, 5), 0
		for i := uint64(0); i < 10000; i++ {
			if f.maybe(i*2 + 1) {
				n++
			}
		}
		return n
	}
	if a, b, c := count(2), count(6), count(12); !(a > b && b > c) {
		t.Fatalf("wrong maybes at 2, 6 and 12 bits: %d %d %d", a, b, c)
	}
}

func TestHashCountIsSevenTenthsOfTheBitsAndAtLeastOne(t *testing.T) {
	for _, c := range []struct{ bits, k int }{{1, 1}, {2, 1}, {8, 5}, {10, 7}, {16, 11}} {
		if got := hashCount(c.bits); got != c.k {
			t.Errorf("%d bits: %d hash functions, want %d", c.bits, got, c.k)
		}
	}
}

func TestFilterMemoryFollowsBitsAndKeys(t *testing.T) {
	var keys []uint64
	for i := uint64(1); i <= 800; i++ {
		keys = append(keys, i)
	}
	if got := newFilter(keys, 8, 1).memory(); got != 800 {
		t.Fatalf("memory %d, want 800 bytes for 800 keys at 8 bits", got)
	}
	if got := newFilter(keys[:1], 1, 1).memory(); got != minFilterBits/8 {
		t.Fatalf("a tiny filter holds %d bytes, want the %d minimum", got, minFilterBits/8)
	}
}

func TestBothArmsAnswerEveryLookupCorrectly(t *testing.T) {
	lookups := []uint64{10, 51, 99, 20, 12, 41, 1, 1 << 40}
	for _, bloom := range []bool{false, true} {
		out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(bloom, lookups...))
		if err != nil || out.Wrong != 0 || out.Lookups != len(lookups) {
			t.Fatalf("bloom=%v: %+v, %v", bloom, out, err)
		}
	}
}

func TestWithoutAFilterAnAbsentKeyReadsOnePagePerRunThatCouldHoldIt(t *testing.T) {
	out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(false, 25))
	if err != nil || out.LookupReads != 2 || out.Wasted != 2 || out.FenceSkips != 0 || out.FilterSkips != 0 {
		t.Fatalf("%+v, %v", out, err)
	}
}

func TestAKeyBelowARunsFirstKeyNeedsNoRead(t *testing.T) {
	out, _ := Run(newFakeDisk(), &fakeMarker{}, smallConfig(false, 5))
	if out.LookupReads != 0 || out.FenceSkips != 2 || out.Absent != 0 {
		t.Fatalf("%+v: a key below every fence should be ruled out in memory", out)
	}
}

func TestWithAFilterAnAbsentKeyUsuallyReadsNothing(t *testing.T) {
	var lookups []uint64
	for k := uint64(1000); k < 1100; k++ {
		lookups = append(lookups, k)
	}
	without, _ := Run(newFakeDisk(), &fakeMarker{}, smallConfig(false, lookups...))
	with, _ := Run(newFakeDisk(), &fakeMarker{}, smallConfig(true, lookups...))
	if with.LookupReads*10 >= without.LookupReads || with.FilterBytes == 0 || without.FilterBytes != 0 {
		t.Fatalf("without %+v, with %+v", without, with)
	}
}

func TestAFoundKeyStopsTheSearchAtTheNewestRunThatHoldsIt(t *testing.T) {
	d := newFakeDisk()
	out, _ := Run(d, &fakeMarker{}, smallConfig(false, 20))
	if out.LookupReads != 1 {
		t.Fatalf("a key in the newest run took %d reads", out.LookupReads)
	}
	out, _ = Run(newFakeDisk(), &fakeMarker{}, smallConfig(false, 21))
	if out.LookupReads != 2 {
		t.Fatalf("a key in the older run took %d reads, want one per run", out.LookupReads)
	}
}

func TestADroppedPageShowsAsAWrongLookup(t *testing.T) {
	for _, bloom := range []bool{false, true} {
		d := newFakeDisk()
		d.lose = func(int64) bool { return true }
		out, err := Run(d, &fakeMarker{}, smallConfig(bloom, 10))
		if err != nil || out.Wrong != 1 {
			t.Fatalf("bloom=%v: %+v, %v", bloom, out, err)
		}
	}
}

func TestRunsAreWrittenOncePerPageAndSyncedPerRun(t *testing.T) {
	d := newFakeDisk()
	if _, err := Run(d, &fakeMarker{}, smallConfig(true, 10)); err != nil {
		t.Fatal(err)
	}
	if len(d.writes) != 4 || d.syncs != 2 {
		t.Fatalf("writes %v, syncs %d: want two pages for each of two runs "+
			"and a sync for each run", d.writes, d.syncs)
	}
}

func TestConfigIsValidated(t *testing.T) {
	good := smallConfig(true, 10)
	mutate := []func(*Config){
		func(c *Config) { c.PageBytes = recordBytes - 1 },
		func(c *Config) { c.BitsPerKey = 0 },
		func(c *Config) { c.Work.Runs = nil },
		func(c *Config) { c.Work.Lookups = nil },
		func(c *Config) { c.Work.Runs = [][]uint64{{0, 5}} },
		func(c *Config) { c.Work.Runs = [][]uint64{{9, 5}} },
		func(c *Config) { c.Work.Runs = [][]uint64{{}} },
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
	for _, c := range []struct {
		bloom bool
		tags  []string
	}{
		{false, []string{"store:runs_written", "client:present_lookup", "client:absent_lookup"}},
		{true, []string{"store:runs_written", "store:filters_built", "client:present_lookup", "client:absent_lookup"}},
	} {
		m := &fakeMarker{}
		if _, err := Run(newFakeDisk(), m, smallConfig(c.bloom, 10, 25, 11, 26)); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(m.tags, c.tags) {
			t.Errorf("bloom=%v: marks %v, want %v", c.bloom, m.tags, c.tags)
		}
	}
}

func TestDrawSharesStoredAndUnstoredLookupsAsAsked(t *testing.T) {
	for seed := uint64(1); seed <= 30; seed++ {
		w := Draw(sim.NewWorld(seed, sim.Options{}).Stream("workload"), 3, 50, 40, 250)
		stored := map[uint64]bool{}
		for _, run := range w.Runs {
			if len(run) != 50 || !slices.IsSorted(run) {
				t.Fatalf("seed %d: run %v", seed, run)
			}
			for _, k := range run {
				if stored[k] {
					t.Fatalf("seed %d: key %d is in two runs", seed, k)
				}
				stored[k] = true
			}
		}
		hits := 0
		for _, k := range w.Lookups {
			if stored[k] {
				hits++
			}
		}
		if len(w.Lookups) != 40 || hits != 10 {
			t.Fatalf("seed %d: %d lookups, %d of them stored, want 40 and 10", seed, len(w.Lookups), hits)
		}
	}
}

func TestSimulatedWorldFilterSavesReadsAndKeepsEveryAnswer(t *testing.T) {
	run := func(bloom bool) Outcome {
		w := sim.NewWorld(exampleSeed, sim.Options{})
		cfg := Config{Bloom: bloom, BitsPerKey: exampleBits, PageBytes: examplePage,
			Work: Draw(w.Stream("workload"), exampleRuns, examplePerRun, exampleLookups, exampleHits)}
		out, err := Run(w.Disk("drawers"), w.Log, cfg)
		if err != nil || out.Wrong != 0 {
			t.Fatalf("bloom=%v: %+v, %v", bloom, out, err)
		}
		return out
	}
	plain, filtered := run(false), run(true)
	if filtered.LookupReads*10 >= plain.LookupReads {
		t.Errorf("reads: plain %d, filtered %d", plain.LookupReads, filtered.LookupReads)
	}
	if filtered.Wasted == 0 {
		t.Error("a filter of 8 bits made no wrong maybe in 600 lookups, " +
			"which is not believable")
	}
	if FalsePositivePerThousand(plain) < 900 || FalsePositivePerThousand(filtered) > 50 {
		t.Errorf("false positives per thousand: plain %d, filtered %d", FalsePositivePerThousand(plain), FalsePositivePerThousand(filtered))
	}
	if filtered.FilterBytes != exampleRuns*examplePerRun*exampleBits/8 {
		t.Errorf("filter memory %d", filtered.FilterBytes)
	}
}

func TestFenceSkipsAreNotEmptyChecksAndFilterNosAre(t *testing.T) {
	// 5 is below every fence; 25 passes both fences. With a filter the second is a no or a wrong maybe.
	out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(true, 5, 25))
	if err != nil || out.FenceSkips != 2 {
		t.Fatalf("%+v, %v", out, err)
	}
	if out.Absent != out.FilterSkips+out.Wasted || out.Absent != 2 {
		t.Fatalf("empty checks %d, filter skips %d, wasted %d: only the key that "+
			"passed the fence counts", out.Absent, out.FilterSkips, out.Wasted)
	}
}
