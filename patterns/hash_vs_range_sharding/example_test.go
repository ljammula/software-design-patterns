package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeMarks records each mark as node:tag.
type fakeMarks struct{ marks []string }

func (m *fakeMarks) Mark(node, tag string) { m.marks = append(m.marks, node+":"+tag) }

// scripted is a Source that returns the next scripted value, modulo the bound.
type scripted struct {
	values []int64
	next   int
}

func (s *scripted) Below(n int64) int64 {
	v := s.values[s.next%len(s.values)] % n
	s.next++
	return v
}

func TestRangeDeskIsByNumberOrder(t *testing.T) {
	c := Config{Shards: 4}
	for _, kw := range [][2]int{{0, 0}, {16383, 0}, {16384, 1}, {40000, 2}, {49152, 3}, {KeySpace - 1, 3}} {
		key, want := kw[0], kw[1]
		if got := c.deskOf(key); got != want {
			t.Errorf("number %d on desk %d, want %d", key, got, want)
		}
	}
}

func TestHashDeskStaysInRangeAndDependsOnSeed(t *testing.T) {
	a, b := Config{Seed: 1, Shards: 8, Hash: true}, Config{Seed: 2, Shards: 8, Hash: true}
	differ := false
	for key := 0; key < 500; key++ {
		da, db := a.deskOf(key), b.deskOf(key)
		if da < 0 || da >= 8 || db < 0 || db >= 8 {
			t.Fatalf("number %d: desks %d and %d", key, da, db)
		}
		differ = differ || da != db
	}
	if !differ {
		t.Fatal("two seeds hashed 500 numbers alike")
	}
}

func TestSequentialBurstLandsOnOneRangeDeskButSpreadsUnderHash(t *testing.T) {
	// a burst starting at number 100 stays inside the first range
	src := &scripted{values: []int64{100}}
	byRange, err := Run(&fakeMarks{}, src, Config{Seed: 1, Shards: 4, Pattern: KeysSequential})
	if err != nil {
		t.Fatal(err)
	}
	if byRange.Busiest != Checkins || byRange.BusiestDesk != 0 {
		t.Fatalf("range: %+v", byRange)
	}
	src = &scripted{values: []int64{100}}
	byHash, _ := Run(&fakeMarks{}, src, Config{Seed: 1, Shards: 4, Hash: true, Pattern: KeysSequential})
	if byHash.BusiestPerThousand(4) > 1200 {
		t.Fatalf("hash left a hot desk: %+v", byHash)
	}
}

func TestBurstAcrossABoundarySplitsTheRangeLoad(t *testing.T) {
	src := &scripted{values: []int64{16384 - 1000}} // 1000 numbers before the boundary, 3000 after
	out, _ := Run(&fakeMarks{}, src, Config{Seed: 1, Shards: 4, Pattern: KeysSequential})
	if out.Busiest != 3000 || out.BusiestDesk != 1 {
		t.Fatalf("%+v", out)
	}
}

func TestScanTouchesTwoRangeDesksAtMostAndEveryHashDesk(t *testing.T) {
	r, h := Config{Shards: 4}, Config{Seed: 3, Shards: 4, Hash: true}
	if got := r.desksTouched(100); got != 1 {
		t.Errorf("a scan inside one range touched %d desks", got)
	}
	if got := r.desksTouched(16384 - 50); got != 2 {
		t.Errorf("a scan across a boundary touched %d desks", got)
	}
	if got := h.desksTouched(100); got != 4 {
		t.Errorf("a hash scan touched %d of 4 desks", got)
	}
}

func TestScanRequestsAddUp(t *testing.T) {
	src := &scripted{values: []int64{100, 50}}
	out, _ := Run(&fakeMarks{}, src, Config{Seed: 1, Shards: 4, Scans: 3})
	if out.Scans != 3 || out.ScanRequests != 3 {
		t.Fatalf("%+v", out)
	}
	if per, ok := out.RequestsPerScanHundredths(); !ok || per != 100 {
		t.Fatalf("per scan %d, %v", per, ok)
	}
	none, _ := Run(&fakeMarks{}, src, Config{Seed: 1, Shards: 4})
	if _, ok := none.RequestsPerScanHundredths(); ok {
		t.Fatal("a run without scans has a scan cost")
	}
}

func TestClusteredWorkloadHasFourRuns(t *testing.T) {
	keys := workload(&scripted{values: []int64{0, 10000, 20000, 30000}}, KeysClustered)
	if len(keys) != Checkins || keys[0] != 0 || keys[999] != 999 || keys[1000] != 10000 || keys[3999] != 30999 {
		t.Fatalf("%d keys, boundaries %v", len(keys), []int{keys[0], keys[999], keys[1000], keys[3999]})
	}
}

func TestMarksComeInOrderAndNameTheBusiestDesk(t *testing.T) {
	m := &fakeMarks{}
	if _, err := Run(m, &scripted{values: []int64{40000}}, Config{Seed: 1, Shards: 4, Pattern: KeysSequential, Scans: 1}); err != nil {
		t.Fatal(err)
	}
	want := []string{"gate:check_in", "desk-3:busiest_desk", "gate:scan", "gate:scan_done"}
	if !slices.Equal(m.marks, want) {
		t.Fatalf("marks %v, want %v", m.marks, want)
	}
}

func TestBadConfigsAreRefused(t *testing.T) {
	for _, c := range []Config{{Shards: 0}, {Shards: 65}, {Shards: 4, Pattern: 3}, {Shards: 4, Scans: -1}} {
		if _, err := Run(&fakeMarks{}, &scripted{values: []int64{1}}, c); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
}

func TestSimulatedWorldRangeIsHotAndHashIsEven(t *testing.T) {
	text, _ := armRun("without", false)
	if !strings.Contains(text, "busiest desk recorded 4000 of 4000") || !strings.Contains(text, "asked 1 of 4") {
		t.Fatalf("range arm:\n%s", text)
	}
	text, w := armRun("with", true)
	if !strings.Contains(text, "asked 4 of 4") || w.Processed() != 0 {
		t.Fatalf("hash arm:\n%s", text)
	}
}

func TestExampleIsTheSameOnEveryRun(t *testing.T) {
	first := (pattern{}).Example()
	for i := 0; i < 3; i++ {
		if (pattern{}).Example() != first {
			t.Fatalf("run %d differs", i)
		}
	}
}

func TestStreamSourceFromAWorldDrivesTheWorkload(t *testing.T) {
	a := sim.NewWorld(5, sim.Options{}).Stream("workload")
	b := sim.NewWorld(5, sim.Options{}).Stream("workload")
	if !slices.Equal(workload(a, KeysRandom), workload(b, KeysRandom)) {
		t.Fatal("the same seed drew two workloads")
	}
}
