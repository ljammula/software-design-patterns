package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func TestRingOwnerIsTheFirstPointAtOrAfterTheHash(t *testing.T) {
	r := &ring{points: []point{{10, 0}, {20, 1}, {30, 2}}}
	cases := []struct {
		h    uint64
		want int
	}{{0, 0}, {10, 0}, {11, 1}, {20, 1}, {21, 2}, {30, 2}}
	for _, c := range cases {
		if got := r.Owner(c.h); got != c.want {
			t.Errorf("hash %d: owner %d, want %d", c.h, got, c.want)
		}
	}
}

func TestRingWrapsPastTheLastPoint(t *testing.T) {
	r := &ring{points: []point{{10, 0}, {20, 1}, {30, 2}}}
	if got := r.Owner(31); got != 0 {
		t.Fatalf("hash past the last point went to %d, want the first point's server 0", got)
	}
}

func TestModPlacerUsesTheRemainder(t *testing.T) {
	if got := (modPlacer{5}).Owner(13); got != 3 {
		t.Fatalf("13 mod 5 placed on %d", got)
	}
}

func TestMovedCountsOnlyChangedOwners(t *testing.T) {
	if got := moved([]int{0, 1, 2, 3}, []int{0, 2, 2, 0}); got != 2 {
		t.Fatalf("moved %d, want 2", got)
	}
}

func TestMaxLoadPerThousandOfAnEvenShare(t *testing.T) {
	// 10 keys on 2 servers: an even share is 5; the busiest holds 8, so 1600 per thousand.
	if got := maxLoadPerThousand([]int{0, 0, 0, 0, 0, 0, 0, 0, 1, 1}, 2); got != 1600 {
		t.Fatalf("got %d, want 1600", got)
	}
	if got := maxLoadPerThousand([]int{0, 1, 0, 1}, 2); got != 1000 {
		t.Fatalf("even split gave %d, want 1000", got)
	}
}

func TestAddingAServerMovesKeysOnlyToTheNewServer(t *testing.T) {
	const seed, nodes = 3, 8
	hashes := make([]uint64, 2000)
	for k := range hashes {
		hashes[k] = hashOf(keyName(seed, k))
	}
	before := owners(newRing(seed, nodes, 16), hashes)
	after := owners(newRing(seed, nodes+1, 16), hashes)
	for k := range hashes {
		if before[k] != after[k] && after[k] != nodes {
			t.Fatalf("key %d moved from server %d to old server %d", k, before[k], after[k])
		}
	}
	if moved(before, after) == 0 {
		t.Fatal("the new server took nothing")
	}
}

func TestModNMovesKeysBetweenOldServersToo(t *testing.T) {
	const nodes = 8
	hashes := make([]uint64, 2000)
	for k := range hashes {
		hashes[k] = hashOf(keyName(3, k))
	}
	before := owners(modPlacer{nodes}, hashes)
	after := owners(modPlacer{nodes + 1}, hashes)
	between := 0
	for k := range hashes {
		if before[k] != after[k] && after[k] != nodes {
			between++
		}
	}
	if between == 0 {
		t.Fatal("no key moved between old servers under mod N")
	}
}

func TestRunMarksThreeStagesInOrder(t *testing.T) {
	m := &fakeMarker{}
	if _, err := Run(m, Config{Seed: 1, Nodes: 4, Keys: 100, Ring: true, VNodes: 4}); err != nil {
		t.Fatal(err)
	}
	want := []string{"client:place", "cache-5:add_node", "client:moved"}
	if !slices.Equal(m.tags, want) {
		t.Fatalf("marks %v, want %v", m.tags, want)
	}
}

func TestRunIsDeterministicAndSeedChangesTheNames(t *testing.T) {
	cfg := Config{Seed: 5, Nodes: 4, Keys: 500, Ring: true, VNodes: 8}
	a, b := run(cfg), run(cfg)
	if a != b {
		t.Fatalf("two runs differ: %+v %+v", a, b)
	}
	cfg.Seed = 6
	if c := run(cfg); c == a {
		t.Fatalf("a different seed gave the same outcome %+v", c)
	}
}

func TestSimulatedWorldRingMovesFewerKeysThanModN(t *testing.T) {
	run := func(cfg Config) (Outcome, *sim.World) {
		w := sim.NewWorld(cfg.Seed, sim.Options{})
		out, err := Run(w.Log, cfg)
		if err != nil {
			t.Fatal(err)
		}
		return out, w
	}
	mod, _ := run(Config{Seed: exampleSeed, Nodes: exampleNodes, Keys: KeyCount})
	ring, w := run(Config{Seed: exampleSeed, Nodes: exampleNodes, Keys: KeyCount, Ring: true, VNodes: exampleVNode})
	if mod.Moved < KeyCount/2 {
		t.Errorf("mod N moved %d keys, want at least %d", mod.Moved, KeyCount/2)
	}
	if limit := 2 * KeyCount / (exampleNodes + 1); ring.Moved > limit {
		t.Errorf("ring moved %d keys, limit %d", ring.Moved, limit)
	}
	marks := 0
	for _, e := range w.Log.Events() {
		if e.Kind == sim.KindMark {
			marks++
		}
	}
	if marks != 3 {
		t.Errorf("the world's log holds %d marks, want 3", marks)
	}
}

func run(cfg Config) Outcome {
	out, err := Run(&fakeMarker{}, cfg)
	if err != nil {
		panic(err)
	}
	return out
}

func TestRunRejectsAConfigThatCannotBePlacedWithoutPanicking(t *testing.T) {
	bad := []struct {
		name string
		cfg  Config
	}{
		{"no servers", Config{Seed: 1, Nodes: 0, Keys: 10}},
		{"negative servers", Config{Seed: 1, Nodes: -3, Keys: 10}},
		{"no keys", Config{Seed: 1, Nodes: 4, Keys: 0}},
		{"ring with no points", Config{Seed: 1, Nodes: 4, Keys: 10, Ring: true, VNodes: 0}},
	}
	for _, tc := range bad {
		m := &fakeMarker{}
		if _, err := Run(m, tc.cfg); err == nil {
			t.Errorf("%s: no error", tc.name)
		} else if len(m.tags) != 0 {
			t.Errorf("%s: marks were written before the config was rejected", tc.name)
		}
	}
	if _, err := Run(&fakeMarker{}, Config{Seed: 1, Nodes: 4, Keys: 10}); err != nil {
		t.Errorf("mod N does not use VNodes, but got %v", err)
	}
}
