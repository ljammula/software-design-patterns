package sim

import (
	"hash/fnv"
	"math/rand/v2"
)

// Rand is one named random stream. Only Uint64 touches the generator; every other draw is built on it.
type Rand struct {
	pcg *rand.PCG
}

func fnv64a(name string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(name))
	return h.Sum64()
}

func newRand(seed uint64, name string) *Rand {
	return &Rand{pcg: rand.NewPCG(seed, fnv64a(name))}
}

// Uint64 returns the next 64 random bits.
func (r *Rand) Uint64() uint64 { return r.pcg.Uint64() }

// Below returns a uniform value in [0, n) by rejection sampling. It panics when n <= 0.
func (r *Rand) Below(n int64) int64 {
	if n <= 0 {
		panic("sim: Below needs n > 0")
	}
	un := uint64(n)
	threshold := (-un) % un // 2^64 mod n: draws below it are rejected so every residue is equally likely
	for {
		x := r.Uint64()
		if x >= threshold {
			return int64(x % un)
		}
	}
}

// Between returns a uniform value in [lo, hi].
func (r *Rand) Between(lo, hi int64) int64 { return lo + r.Below(hi-lo+1) }

// PerThousand is true with probability p/1000.
func (r *Rand) PerThousand(p int64) bool { return r.Below(1000) < p }

// Pick returns a uniform index in [0, n).
func (r *Rand) Pick(n int) int { return int(r.Below(int64(n))) }

// Shuffle permutes n items with Fisher-Yates.
func (r *Rand) Shuffle(n int, swap func(i, j int)) {
	for i := n - 1; i > 0; i-- {
		swap(i, int(r.Below(int64(i+1))))
	}
}
