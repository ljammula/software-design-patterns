package sim

import "testing"

func TestBelowStaysInRange(t *testing.T) {
	r := newRand(7, "x")
	for _, n := range []int64{1, 2, 3, 1000} {
		for i := 0; i < 10000; i++ {
			if v := r.Below(n); v < 0 || v >= n {
				t.Fatalf("Below(%d) = %d", n, v)
			}
		}
	}
}

func TestBelowPanicsOnNonPositive(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	newRand(1, "x").Below(0)
}

func TestSameSeedAndNameSameSequence(t *testing.T) {
	a, b := newRand(5, "net"), newRand(5, "net")
	for i := 0; i < 100; i++ {
		if a.Uint64() != b.Uint64() {
			t.Fatal("sequences differ")
		}
	}
}

func TestDifferentNamesDifferentSequences(t *testing.T) {
	a, b := newRand(5, "net"), newRand(5, "disk")
	same := 0
	for i := 0; i < 100; i++ {
		if a.Uint64() == b.Uint64() {
			same++
		}
	}
	if same > 1 {
		t.Fatalf("%d equal draws", same)
	}
}

func TestBetweenAndShuffle(t *testing.T) {
	r := newRand(3, "s")
	for i := 0; i < 1000; i++ {
		if v := r.Between(4, 6); v < 4 || v > 6 {
			t.Fatalf("Between = %d", v)
		}
	}
	xs := []int{0, 1, 2, 3, 4, 5}
	r.Shuffle(len(xs), func(i, j int) { xs[i], xs[j] = xs[j], xs[i] })
	seen := 0
	for _, x := range xs {
		seen |= 1 << x
	}
	if seen != 63 {
		t.Fatalf("shuffle lost items: %v", xs)
	}
}
