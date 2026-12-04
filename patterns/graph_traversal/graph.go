package main

import (
	"encoding/binary"
	"errors"
	"slices"

	"github.com/ljammula/software-design-patterns/sim"
)

// Graph holds, for each node, the nodes it references. Node i references only lower numbers, so the
// graph has no cycles.
type Graph struct {
	Refs [][]int
}

// Draw makes a graph of nodes nodes from the world's workload stream. Node i references fan distinct
// nodes drawn uniformly from 0 to i-1, or all of them when it has fewer than fan below it.
func Draw(r *sim.Rand, nodes, fan int) Graph {
	g := Graph{Refs: make([][]int, nodes)}
	for i := range g.Refs {
		want := min(fan, i)
		seen := map[int]bool{}
		for len(g.Refs[i]) < want {
			if ref := r.Pick(i); !seen[ref] {
				seen[ref] = true
				g.Refs[i] = append(g.Refs[i], ref)
			}
		}
		slices.Sort(g.Refs[i])
	}
	return g
}

// Reach is every node within depth references of start, not counting start, in order. It works on the
// graph in memory, apart from any server, so a run can be checked against it.
func Reach(g Graph, start, depth int) []int {
	seen := map[int]bool{start: true}
	var found []int
	frontier := []int{start}
	for d := 0; d < depth; d++ {
		var next []int
		for _, n := range frontier {
			for _, ref := range g.Refs[n] {
				if !seen[ref] {
					seen[ref] = true
					found = append(found, ref)
					next = append(next, ref)
				}
			}
		}
		frontier = next
	}
	slices.Sort(found)
	return found
}

// A record is stored on its own page: a 4-byte count and then each referenced node as 4 bytes.
const refBytes = 4

func encodeRecord(refs []int) []byte {
	b := make([]byte, refBytes*(1+len(refs)))
	binary.BigEndian.PutUint32(b, uint32(len(refs)))
	for i, ref := range refs {
		binary.BigEndian.PutUint32(b[refBytes*(1+i):], uint32(ref))
	}
	return b
}

var errBadRecord = errors.New("graph_traversal: a record came back short or missing")

func decodeRecord(b []byte) ([]int, error) {
	if len(b) < refBytes {
		return nil, errBadRecord
	}
	n := int(binary.BigEndian.Uint32(b))
	if len(b) < refBytes*(1+n) {
		return nil, errBadRecord
	}
	refs := make([]int, n)
	for i := range refs {
		refs[i] = int(binary.BigEndian.Uint32(b[refBytes*(1+i):]))
	}
	return refs, nil
}

// Load writes every node's record to its own page and syncs.
func Load(d Disk, g Graph) error {
	for i, refs := range g.Refs {
		if err := d.Write(int64(i), encodeRecord(refs)); err != nil {
			return err
		}
	}
	return d.Sync()
}
