package main

// filter is a Bloom filter: a bit array and k hash functions. Adding a key sets k bits; asking about a
// key reads the same k bits. If any is clear the key was never added. If all are set it may have been.
type filter struct {
	words []uint64
	bits  uint64
	k     int
	salt  uint64
}

const (
	minFilterBits = 64
	golden        = 0x9E3779B97F4A7C15
)

// hashCount is the number of hash functions that suits a filter of bitsPerKey bits for each key: about
// 0.7 times it (the optimum is ln 2 times it), and never fewer than one.
func hashCount(bitsPerKey int) int { return max(1, bitsPerKey*7/10) }

// newFilter builds a filter for keys with bitsPerKey bits each. The salt makes the filters of different
// runs use different bit positions for the same key.
func newFilter(keys []uint64, bitsPerKey int, salt uint64) *filter {
	bits := uint64(max(minFilterBits, bitsPerKey*len(keys)))
	f := &filter{words: make([]uint64, (bits+63)/64), bits: bits, k: hashCount(bitsPerKey), salt: salt}
	for _, key := range keys {
		for i := 0; i < f.k; i++ {
			p := f.position(key, i)
			f.words[p/64] |= 1 << (p % 64)
		}
	}
	return f
}

// mix scrambles 64 bits so that nearby inputs give unrelated outputs (the splitmix64 finaliser).
func mix(x uint64) uint64 {
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

// position is the bit that hash function i picks for key.
func (f *filter) position(key uint64, i int) uint64 {
	return mix((key+uint64(i+1)*golden)^f.salt) % f.bits
}

// maybe is false when the key is certainly not in the set, and true when it may be.
func (f *filter) maybe(key uint64) bool {
	for i := 0; i < f.k; i++ {
		p := f.position(key, i)
		if f.words[p/64]&(1<<(p%64)) == 0 {
			return false
		}
	}
	return true
}

// memory is the bytes the filter holds.
func (f *filter) memory() int64 { return int64(len(f.words)) * 8 }
