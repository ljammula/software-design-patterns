package sim

import (
	"bytes"
	"slices"
	"testing"
)

// survivors writes pages 0..n-1 unsynced, crashes the node, and returns the pages that came back.
func survivors(t *testing.T, seed uint64, n int, torn bool) (*Disk, []int64) {
	t.Helper()
	w := NewWorld(seed, Options{TornPages: torn, Faults: []Fault{Crash("a", 10, 20)}})
	w.AddNode("a", &recorder{w: w})
	d := w.Disk("a")
	w.After("a", 1, func() {
		for i := 0; i < n; i++ {
			if err := d.Write(int64(i), bytes.Repeat([]byte{byte('a' + i)}, 8)); err != nil {
				t.Fatal(err)
			}
		}
	})
	w.Run(100)
	var got []int64
	for i := 0; i < n; i++ {
		if _, ok := d.durable[int64(i)]; ok {
			got = append(got, int64(i))
		}
	}
	return d, got
}

func TestSyncedPagesSurviveACrash(t *testing.T) {
	w := NewWorld(1, Options{Faults: []Fault{Crash("a", 10, 20)}})
	w.AddNode("a", &recorder{w: w})
	d := w.Disk("a")
	w.After("a", 1, func() {
		_ = d.Write(1, []byte("durable"))
		_ = d.Sync()
		_ = d.Write(1, []byte("buffered"))
	})
	w.Run(100)
	got, ok, err := d.Read(1)
	if err != nil || !ok || (string(got) != "durable" && string(got) != "buffered") {
		t.Fatalf("page 1 = %q ok=%v err=%v", got, ok, err)
	}
	if len(d.durable) != 1 {
		t.Fatalf("durable %v", d.durable)
	}
}

func TestSyncedPageSurvivesWhenBufferedWriteIsLost(t *testing.T) {
	// A buffered overwrite of a synced page may be lost, never the synced bytes themselves.
	lost := false
	for seed := uint64(0); seed < 20 && !lost; seed++ {
		w := NewWorld(seed, Options{Faults: []Fault{Crash("a", 10, 20)}})
		w.AddNode("a", &recorder{w: w})
		d := w.Disk("a")
		w.After("a", 1, func() {
			_ = d.Write(1, []byte("durable"))
			_ = d.Sync()
			_ = d.Write(1, []byte("buffered"))
		})
		w.Run(100)
		lost = string(d.durable[1]) == "durable"
	}
	if !lost {
		t.Fatal("no seed lost the buffered overwrite")
	}
}

func TestSurvivingSubsetIsDeterministicAndPartial(t *testing.T) {
	_, first := survivors(t, 42, 20, false)
	for i := 0; i < 3; i++ {
		if _, again := survivors(t, 42, 20, false); !slices.Equal(first, again) {
			t.Fatalf("subset changed: %v vs %v", first, again)
		}
	}
	if len(first) == 0 || len(first) == 20 {
		t.Fatalf("subset is %d of 20", len(first))
	}
}

func TestTornPageIsHalfNewHalfOld(t *testing.T) {
	w := NewWorld(3, Options{TornPages: true, Faults: []Fault{Crash("a", 10, 20)}})
	w.AddNode("a", &recorder{w: w})
	d := w.Disk("a")
	w.After("a", 1, func() {
		_ = d.Write(7, []byte("OLDOLDOL"))
		_ = d.Sync()
		_ = d.Write(7, []byte("newnewne"))
	})
	torn := false
	for seed := uint64(0); seed < 30 && !torn; seed++ {
		w = NewWorld(seed, Options{TornPages: true, Faults: []Fault{Crash("a", 10, 20)}})
		w.AddNode("a", &recorder{w: w})
		d = w.Disk("a")
		w.After("a", 1, func() {
			_ = d.Write(7, []byte("OLDOLDOL"))
			_ = d.Sync()
			_ = d.Write(7, []byte("newnewne"))
		})
		w.Run(100)
		torn = string(d.durable[7]) == "newnLDOL"
		if got := string(d.durable[7]); got != "OLDOLDOL" && got != "newnLDOL" {
			t.Fatalf("unexpected page %q", got)
		}
	}
	if !torn {
		t.Fatal("no seed produced a torn page")
	}
}

func TestTornPageWithoutPreviousBytesIsZeroPadded(t *testing.T) {
	if got := string(tear([]byte("newnewne"), nil)); got != "newn\x00\x00\x00\x00" {
		t.Fatalf("got %q", got)
	}
}

func TestTornPageTearsAgainstBytesDurableAtTheTear(t *testing.T) {
	seen := map[string]bool{}
	for seed := uint64(0); seed < 60; seed++ {
		w := NewWorld(seed, Options{TornPages: true, Faults: []Fault{Crash("a", 10, 20)}})
		w.AddNode("a", &recorder{w: w})
		d := w.Disk("a")
		w.After("a", 1, func() {
			_ = d.Write(7, []byte("OLDOLDOL"))
			_ = d.Sync()
			_ = d.Write(7, []byte("11111111"))
			_ = d.Write(7, []byte("22222222"))
		})
		w.Run(100)
		got := string(d.durable[7])
		switch got {
		case "22221111", "2222LDOL", "1111LDOL", "OLDOLDOL":
			seen[got] = true
		default:
			t.Fatalf("seed %d: page %q", seed, got)
		}
	}
	if !seen["22221111"] || !seen["2222LDOL"] {
		t.Fatalf("outcomes seen: %v", seen)
	}
}

func TestDurableCopiesOnlySyncedPagesAndIgnoresCrashAfter(t *testing.T) {
	w := NewWorld(1, Options{Faults: []Fault{CrashAfter("a", 3)}})
	w.AddNode("a", &recorder{w: w})
	d := w.Disk("a")
	_ = d.Write(1, []byte("one"))
	_ = d.Sync()
	_ = d.Write(2, []byte("two")) // buffered: the next operation would crash the disk
	before := d.ops
	snap := d.Durable()
	if len(snap) != 1 || string(snap[1]) != "one" {
		t.Fatalf("snapshot %v", snap)
	}
	if d.ops != before || d.w.node("a").downs != 0 {
		t.Fatal("taking a snapshot counted as a disk operation or crashed the node")
	}
	snap[1][0] = 'X'
	if string(d.durable[1]) != "one" {
		t.Fatal("the snapshot shares memory with the disk")
	}
}
