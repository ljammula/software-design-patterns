package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
)

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// KeyCount is how many keys the example and the comparison place.
const KeyCount = 10000

// Config is one placement experiment: Nodes servers grow to Nodes+1.
// Ring selects the hash ring with VNodes points per server; otherwise a key goes to hash mod N.
// Seed salts every name, so each seed is a different set of keys and servers.
type Config struct {
	Seed   uint64
	Nodes  int
	Keys   int
	Ring   bool
	VNodes int
}

// Outcome is what growing the cluster by one server did.
type Outcome struct {
	Moved              int // keys whose server changed
	MaxLoadPerThousand int // busiest server's keys per thousand of an even share, after the join
}

// Placer maps a key's hash to a server number.
type Placer interface {
	Owner(h uint64) int
}

type modPlacer struct{ n int }

func (m modPlacer) Owner(h uint64) int { return int(h % uint64(m.n)) }

type point struct {
	at   uint64
	node int
}

// ring is a circle of hash values; a key belongs to the first server point at or after its own hash.
type ring struct{ points []point }

func hashOf(s string) uint64 {
	sum := sha256.Sum256([]byte(s))
	return binary.BigEndian.Uint64(sum[:8])
}

func serverName(seed uint64, node int) string {
	return "s" + strconv.FormatUint(seed, 10) + "/cache-" + strconv.Itoa(node+1)
}

func keyName(seed uint64, k int) string {
	return "s" + strconv.FormatUint(seed, 10) + "/tile-" + strconv.Itoa(k)
}

func newRing(seed uint64, nodes, vnodes int) *ring {
	r := &ring{}
	for n := 0; n < nodes; n++ {
		for v := 0; v < vnodes; v++ {
			r.points = append(r.points, point{hashOf(serverName(seed, n) + "#" + strconv.Itoa(v)), n})
		}
	}
	slices.SortFunc(r.points, func(a, b point) int {
		return cmp.Or(cmp.Compare(a.at, b.at), a.node-b.node)
	})
	return r
}

// Owner walks clockwise from h to the first point; past the last point it wraps to the first.
func (r *ring) Owner(h uint64) int {
	i, _ := slices.BinarySearchFunc(r.points, h, func(p point, h uint64) int { return cmp.Compare(p.at, h) })
	if i == len(r.points) {
		i = 0
	}
	return r.points[i].node
}

func placerFor(cfg Config, nodes int) Placer {
	if cfg.Ring {
		return newRing(cfg.Seed, nodes, cfg.VNodes)
	}
	return modPlacer{nodes}
}

func owners(p Placer, hashes []uint64) []int {
	out := make([]int, len(hashes))
	for i, h := range hashes {
		out[i] = p.Owner(h)
	}
	return out
}

func moved(before, after []int) int {
	n := 0
	for i := range before {
		if before[i] != after[i] {
			n++
		}
	}
	return n
}

// maxLoadPerThousand is the busiest server's key count per thousand of keys/nodes, rounded down.
func maxLoadPerThousand(owned []int, nodes int) int {
	counts := make([]int, nodes)
	for _, o := range owned {
		counts[o]++
	}
	return slices.Max(counts) * 1000 * nodes / len(owned)
}

// validate rejects a config that would divide by zero or place nothing. VNodes counts only for a ring.
func (c Config) validate() error {
	switch {
	case c.Nodes <= 0:
		return fmt.Errorf("consistent_hashing: Nodes is %d, want at least 1", c.Nodes)
	case c.Keys <= 0:
		return fmt.Errorf("consistent_hashing: Keys is %d, want at least 1", c.Keys)
	case c.Ring && c.VNodes <= 0:
		return fmt.Errorf("consistent_hashing: VNodes is %d, want at least 1 for a ring", c.VNodes)
	}
	return nil
}

// Run places the keys on cfg.Nodes servers, adds one server, and places them again.
// It returns an error for a config that cannot be placed.
func Run(mark Marker, cfg Config) (Outcome, error) {
	if err := cfg.validate(); err != nil {
		return Outcome{}, err
	}
	hashes := make([]uint64, cfg.Keys)
	for k := range hashes {
		hashes[k] = hashOf(keyName(cfg.Seed, k))
	}
	mark.Mark("client", "place")
	before := owners(placerFor(cfg, cfg.Nodes), hashes)
	mark.Mark("cache-"+strconv.Itoa(cfg.Nodes+1), "add_node")
	after := owners(placerFor(cfg, cfg.Nodes+1), hashes)
	out := Outcome{Moved: moved(before, after), MaxLoadPerThousand: maxLoadPerThousand(after, cfg.Nodes+1)}
	mark.Mark("client", "moved")
	return out, nil
}
