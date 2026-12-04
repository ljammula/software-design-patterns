package main

import (
	"fmt"
	"strconv"
)

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Source is the random stream the workload is drawn from.
type Source interface {
	Below(n int64) int64
}

const (
	// KeySpace is how many wristband numbers exist: 0 to KeySpace-1.
	KeySpace = 65536
	// Checkins is how many point operations a run makes.
	Checkins = 4000
	// ScanWidth is how many numbers in a row one scan asks for.
	ScanWidth = 100
	maxShards = 64
	clusters  = 4
)

// Key patterns: how the checked-in wristband numbers are spread over the number space.
const (
	KeysRandom     = 0 // every number drawn uniformly
	KeysSequential = 1 // one run of consecutive numbers
	KeysClustered  = 2 // four runs of consecutive numbers at random places
)

// Config is one experiment: Checkins point writes and Scans range reads over Shards desks.
// Hash selects hash sharding; otherwise the number space is cut into equal ranges.
type Config struct {
	Seed    uint64
	Shards  int
	Hash    bool
	Pattern int
	Scans   int
}

// Outcome is the load the run put on the desks.
type Outcome struct {
	Busiest      int // check-ins on the busiest desk
	BusiestDesk  int // its index, from 0
	Checkins     int
	Scans        int
	ScanRequests int // desk requests all scans made: each scan asks every desk that holds one of its numbers
}

// BusiestPerThousand is the busiest desk's check-ins per thousand of an even share.
func (o Outcome) BusiestPerThousand(shards int) int64 {
	return int64(o.Busiest) * 1000 * int64(shards) / int64(o.Checkins)
}

// RequestsPerScanHundredths is the desks a scan visits on average, times 100; false when no scan ran.
func (o Outcome) RequestsPerScanHundredths() (int64, bool) {
	if o.Scans == 0 {
		return 0, false
	}
	return int64(o.ScanRequests) * 100 / int64(o.Scans), true
}

// splitmix is a 64-bit integer mixing function; a different salt gives a different assignment.
func splitmix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// deskOf is the desk that records wristband number key.
func (c Config) deskOf(key int) int {
	if c.Hash {
		return int(splitmix(c.Seed<<20^uint64(key)) % uint64(c.Shards))
	}
	return key * c.Shards / KeySpace
}

func (c Config) validate() error {
	switch {
	case c.Shards < 1 || c.Shards > maxShards:
		return fmt.Errorf("hash_vs_range_sharding: Shards is %d, want 1 to %d", c.Shards, maxShards)
	case c.Pattern < KeysRandom || c.Pattern > KeysClustered:
		return fmt.Errorf("hash_vs_range_sharding: Pattern is %d, want 0 to 2", c.Pattern)
	case c.Scans < 0:
		return fmt.Errorf("hash_vs_range_sharding: Scans is %d, want 0 or more", c.Scans)
	}
	return nil
}

// workload lists the wristband numbers checked in, in order.
func workload(rnd Source, pattern int) []int {
	keys := make([]int, 0, Checkins)
	switch pattern {
	case KeysSequential:
		return run(keys, int(rnd.Below(KeySpace-Checkins+1)), Checkins)
	case KeysClustered:
		for i := 0; i < clusters; i++ {
			keys = run(keys, int(rnd.Below(KeySpace-Checkins/clusters+1)), Checkins/clusters)
		}
		return keys
	}
	for len(keys) < Checkins {
		keys = append(keys, int(rnd.Below(KeySpace)))
	}
	return keys
}

// run appends n consecutive numbers from start.
func run(keys []int, start, n int) []int {
	for k := start; k < start+n; k++ {
		keys = append(keys, k)
	}
	return keys
}

// desksTouched counts the distinct desks that hold a number in lo to lo+ScanWidth-1.
func (c Config) desksTouched(lo int) int {
	seen := make([]bool, c.Shards)
	n := 0
	for k := lo; k < lo+ScanWidth; k++ {
		if d := c.deskOf(k); !seen[d] {
			seen[d] = true
			n++
		}
	}
	return n
}

// Run checks the guests in, then makes cfg.Scans scans, each over ScanWidth numbers in a row.
// It returns an error for a config that cannot be placed.
func Run(mark Marker, rnd Source, cfg Config) (Outcome, error) {
	if err := cfg.validate(); err != nil {
		return Outcome{}, err
	}
	keys := workload(rnd, cfg.Pattern)
	mark.Mark("gate", "check_in")
	load := make([]int, cfg.Shards)
	for _, k := range keys {
		load[cfg.deskOf(k)]++
	}
	out := Outcome{Checkins: len(keys), Scans: cfg.Scans}
	for d, n := range load {
		if n > out.Busiest {
			out.Busiest, out.BusiestDesk = n, d
		}
	}
	mark.Mark("desk-"+strconv.Itoa(out.BusiestDesk+1), "busiest_desk")
	if cfg.Scans > 0 {
		mark.Mark("gate", "scan")
	}
	for i := 0; i < cfg.Scans; i++ {
		out.ScanRequests += cfg.desksTouched(int(rnd.Below(KeySpace - ScanWidth + 1)))
	}
	mark.Mark("gate", "scan_done")
	return out, nil
}
