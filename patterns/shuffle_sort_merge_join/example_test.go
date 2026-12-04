package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeNet delivers synchronously, in send order.
type fakeNet struct {
	names    []string
	handlers []sim.Handler
}

func (n *fakeNet) AddNode(name string, h sim.Handler) {
	n.names = append(n.names, name)
	n.handlers = append(n.handlers, h)
}

func (n *fakeNet) Send(from, to string, msg any) {
	n.handlers[slices.Index(n.names, to)].Receive(from, msg)
}

type fakeMarker struct{ tags, results []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func (m *fakeMarker) Result(node, name, data string) {
	m.results = append(m.results, node+":"+name+":"+data)
}

func run(cfg Config, left, right []Rec) (*Outcome, *fakeMarker) {
	m := &fakeMarker{}
	return Run(&fakeNet{}, m, cfg, left, right), m
}

func recs(keys ...int64) []Rec {
	var out []Rec
	for i, k := range keys {
		out = append(out, Rec{Key: k, Val: int64(i + 1)})
	}
	return out
}

func TestMergeJoinPairsEveryEqualKeyCombination(t *testing.T) {
	left, right := recs(3, 1, 3, 2), recs(3, 3, 2, 9, 1)
	out, _ := run(Config{N: 4, Workers: 1, Merge: true}, slices.Clone(left), slices.Clone(right))
	if want := allPairs(left, right); !SamePairs(out.Pairs, want) || len(want) != 6 {
		t.Fatalf("got %v, want %v", out.Pairs, want)
	}
}

func TestMergeJoinOnSeveralWorkersGivesTheSameRows(t *testing.T) {
	left, right := recs(5, 6, 7, 8, 5, 9, 10, 11), recs(5, 5, 7, 12, 11, 11, 6, 6)
	for workers := 1; workers <= 5; workers++ {
		out, _ := run(Config{N: 8, Workers: workers, Merge: true}, slices.Clone(left), slices.Clone(right))
		if !SamePairs(out.Pairs, allPairs(left, right)) || out.Finished != workers {
			t.Errorf("%d workers: %+v", workers, *out)
		}
	}
}

func TestNestedWorkerComparesEveryPairAndHoldsTheLeftInput(t *testing.T) {
	left, right := recs(1, 2, 3, 4, 5), recs(5, 1, 1)
	out, _ := run(Config{N: 5, Workers: 4}, left, right)
	if out.Comparisons != 15 || out.PeakRecords[0] != 5 || len(out.PeakRecords) != 1 {
		t.Fatalf("%+v", *out)
	}
	if !SamePairs(out.Pairs, allPairs(left, right)) {
		t.Fatalf("rows %v", out.Pairs)
	}
}

func TestMergeWorkerHoldsItsShareOfBothInputs(t *testing.T) {
	left, right := recs(0, 1, 2, 3, 4, 5, 6, 7), recs(0, 1, 2, 3, 4, 5, 6, 7)
	out, _ := run(Config{N: 8, Workers: 2, Merge: true}, left, right)
	if out.PeakRecords[0]+out.PeakRecords[1] != 16 {
		t.Fatalf("workers hold %v of 16 records", out.PeakRecords)
	}
}

func TestEqualKeysGoToTheSameWorker(t *testing.T) {
	for key := int64(0); key < 200; key++ {
		if ownerOf(key, 7) != ownerOf(key, 7) || ownerOf(key, 7) < 0 || ownerOf(key, 7) >= 7 {
			t.Fatalf("key %d: owner %d", key, ownerOf(key, 7))
		}
	}
	used := make([]bool, 4)
	for key := int64(0); key < 200; key++ {
		used[ownerOf(key, 4)] = true
	}
	if slices.Contains(used, false) {
		t.Fatalf("a worker got no key: %v", used)
	}
}

func TestMergeComparisonsAreCountedAndFarBelowAllPairs(t *testing.T) {
	var n int64
	left, right := recs(), recs()
	for i := int64(0); i < 200; i++ {
		left, right = append(left, Rec{Key: (i * 7) % 200}), append(right, Rec{Key: (i * 13) % 200})
	}
	sortedMergeJoin(left, right, counter{&n})
	if n < 200 || n > 200*200/10 {
		t.Fatalf("%d comparisons for two lists of 200", n)
	}
}

func TestStagesAreMarkedOnceEach(t *testing.T) {
	_, m := run(Config{N: 4, Workers: 2, Merge: true}, recs(0, 1, 2, 3), recs(0, 1, 2, 3))
	for _, tag := range []string{"shuffle", "sort", "merge", "joined"} {
		count := 0
		for _, s := range m.tags {
			if strings.HasSuffix(s, ":"+tag) {
				count++
			}
		}
		if count != 1 {
			t.Errorf("%s marked %d times in %v", tag, count, m.tags)
		}
	}
	if len(m.results) != 2 {
		t.Errorf("results %v", m.results)
	}
}

func TestLargestGroupCountsBothInputs(t *testing.T) {
	if got := LargestGroup(recs(1, 2, 2), recs(2, 3, 1)); got != 3 {
		t.Fatalf("got %d", got)
	}
	if LargestGroup(nil, nil) != 0 {
		t.Fatal("empty inputs have a group")
	}
}

func TestSamePairsIgnoresOrderButNotContent(t *testing.T) {
	a := []Pair{{1, 2, 3}, {4, 5, 6}}
	if !SamePairs(a, []Pair{{4, 5, 6}, {1, 2, 3}}) || SamePairs(a, []Pair{{1, 2, 3}, {4, 5, 7}}) || SamePairs(a, a[:1]) {
		t.Fatal("SamePairs misjudged")
	}
}

func TestSimulatedWorldSameRowsFewerComparisonsLessMemory(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		without, _ := Scenario(Config{Seed: seed, N: exampleRecords})
		with, _ := Scenario(Config{Seed: seed, N: exampleRecords, Workers: exampleWorkers, Merge: true})
		if !SamePairs(without.Pairs, with.Pairs) || without.Finished != 1 || with.Finished != exampleWorkers {
			t.Fatalf("seed %d: rows differ or a worker did not finish", seed)
		}
		if with.Comparisons >= without.Comparisons || slices.Max(with.PeakRecords) >= slices.Max(without.PeakRecords) {
			t.Fatalf("seed %d: with %d comparisons and %v held, without %d and %v", seed,
				with.Comparisons, with.PeakRecords, without.Comparisons, without.PeakRecords)
		}
	}
}
