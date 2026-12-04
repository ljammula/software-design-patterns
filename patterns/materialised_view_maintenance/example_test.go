package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeDisk keeps pages in memory and records every read and write.
type fakeDisk struct {
	pages   map[int64][]byte
	reads   []int64
	writes  []int64
	failOn  int64 // a read of this page fails, when failing is set
	failing bool
}

func newDisk() *fakeDisk { return &fakeDisk{pages: map[int64][]byte{}} }

func (d *fakeDisk) Write(page int64, data []byte) error {
	d.writes = append(d.writes, page)
	d.pages[page] = append([]byte(nil), data...)
	return nil
}

func (d *fakeDisk) Read(page int64) ([]byte, bool, error) {
	if d.failing && page == d.failOn {
		return nil, false, errors.New("disk failed")
	}
	d.reads = append(d.reads, page)
	data, ok := d.pages[page]
	return data, ok, nil
}

func (d *fakeDisk) Sync() error { return nil }

func (d *fakeDisk) forget() { d.reads, d.writes = nil, nil }

type fakeMarks struct{ tags []string }

func (m *fakeMarks) Mark(_, tag string) { m.tags = append(m.tags, tag) }

// twentyDeliveries is 20 deliveries of 10 kg of glass: three delivery pages.
func twentyDeliveries() []Row {
	rows := make([]Row, 20)
	for i := range rows {
		rows[i] = Row{Material: 0, Kg: 10}
	}
	return rows
}

func runOps(view bool, ops ...Op) (Outcome, *fakeDisk, *fakeMarks) {
	d, m := newDisk(), &fakeMarks{}
	out, err := Run(d, m, Config{View: view, Work: Workload{Start: twentyDeliveries(), Ops: ops}})
	if err != nil {
		panic(err)
	}
	return out, d, m
}

func TestWithoutAViewABoardReadsEveryDeliveryPage(t *testing.T) {
	out, d, _ := runOps(false, Op{Kind: OpBoard})
	if out.BoardOps != 3 || out.Wrong != 0 {
		t.Fatalf("%+v", out)
	}
	if got := d.reads[len(d.reads)-3:]; !slices.Equal(got, []int64{0, 1, 2}) {
		t.Fatalf("pages read %v", d.reads)
	}
}

func TestWithAViewABoardReadsOnePage(t *testing.T) {
	out, d, _ := runOps(true, Op{Kind: OpBoard})
	if out.BoardOps != 1 || out.Wrong != 0 || d.reads[len(d.reads)-1] != viewPage {
		t.Fatalf("%+v, reads %v", out, d.reads)
	}
}

func TestAWeighingAddsADeliveryAndWithAViewAdjustsTheTotals(t *testing.T) {
	weigh := Op{Kind: OpWeigh, Row: Row{Material: 1, Kg: 7}}
	without, _, _ := runOps(false, weigh, Op{Kind: OpBoard})
	if without.UpdateOps != 2 || without.Wrong != 0 {
		t.Fatalf("without a view: %+v", without)
	}
	with, d, _ := runOps(true, weigh, Op{Kind: OpBoard})
	if with.UpdateOps != 4 || with.Wrong != 0 {
		t.Fatalf("with a view: %+v", with)
	}
	if !slices.Contains(d.writes, viewPage) || string(d.pages[viewPage]) != "200,7,0,0,0" {
		t.Fatalf("view page %q", d.pages[viewPage])
	}
	if string(d.pages[2]) != "0:10;0:10;0:10;0:10;1:7" {
		t.Fatalf("delivery page 2 %q", d.pages[2])
	}
}

func TestAVoidKeepsTheDeliveryButTakesItOutOfTheTotals(t *testing.T) {
	for _, view := range []bool{false, true} {
		out, d, _ := runOps(view, Op{Kind: OpVoid, Target: 9}, Op{Kind: OpBoard})
		if out.Wrong != 0 {
			t.Fatalf("view %v: %+v", view, out)
		}
		if got := string(d.pages[1]); got != "0:10;-0:10;0:10;0:10;0:10;0:10;0:10;0:10" {
			t.Fatalf("view %v: page 1 %q", view, got)
		}
		if view && string(d.pages[viewPage]) != "190,0,0,0,0" {
			t.Fatalf("view page %q", d.pages[viewPage])
		}
	}
}

func TestABoardCheckedAgainstTheTrueTotalsCatchesAStaleView(t *testing.T) {
	d, m := newDisk(), &fakeMarks{}
	cfg := Config{View: true, Work: Workload{Start: twentyDeliveries(), Ops: []Op{{Kind: OpBoard}}}}
	if err := setup(d, cfg); err != nil {
		t.Fatal(err)
	}
	d.pages[viewPage] = []byte("190,0,0,0,0")
	c := &centre{disk: &counted{Disk: d}, mark: m, cfg: cfg, next: 20, truth: []int64{200, 0, 0, 0, 0}}
	if _, err := c.run(); err != nil || c.out.Wrong != 1 {
		t.Fatalf("err %v, wrong %d", err, c.out.Wrong)
	}
}

func TestADiskErrorEndsTheRun(t *testing.T) {
	d := newDisk()
	d.failing, d.failOn = true, viewPage
	_, err := Run(d, &fakeMarks{}, Config{View: true, Work: Workload{Start: twentyDeliveries(), Ops: []Op{{Kind: OpBoard}}}})
	if err == nil {
		t.Fatal("a failed read was ignored")
	}
}

func TestSetupIsNotCounted(t *testing.T) {
	out, d, _ := runOps(true, Op{Kind: OpBoard})
	if out.Ops() != 1 || len(d.writes) < 4 {
		t.Fatalf("ops %d, setup writes %v", out.Ops(), d.writes)
	}
}

func TestConfigNeedsDeliveriesAndOperations(t *testing.T) {
	if _, err := Run(newDisk(), &fakeMarks{}, Config{Work: Workload{Ops: []Op{{Kind: OpBoard}}}}); err == nil {
		t.Error("no deliveries was accepted")
	}
	if _, err := Run(newDisk(), &fakeMarks{}, Config{Work: Workload{Start: twentyDeliveries()}}); err == nil {
		t.Error("no operations was accepted")
	}
}

func TestEachStageIsMarkedOnce(t *testing.T) {
	_, _, m := runOps(true, Op{Kind: OpWeigh, Row: Row{Material: 2, Kg: 3}}, Op{Kind: OpWeigh, Row: Row{Material: 2, Kg: 3}},
		Op{Kind: OpBoard}, Op{Kind: OpBoard})
	if !slices.Equal(m.tags, []string{"weigh", "update_view", "board"}) {
		t.Fatalf("marks %v", m.tags)
	}
	_, _, m = runOps(false, Op{Kind: OpWeigh, Row: Row{Material: 2, Kg: 3}}, Op{Kind: OpBoard})
	if !slices.Equal(m.tags, []string{"weigh", "board"}) {
		t.Fatalf("marks without a view %v", m.tags)
	}
}

func TestADrawnWorkloadStartsWithAnUpdateAndVoidsOnlyLiveDeliveries(t *testing.T) {
	for seed := uint64(1); seed <= 200; seed++ {
		w := sim.NewWorld(seed, sim.Options{})
		work := Draw(w.Stream("workload"), 10, 40, 25)
		if len(work.Ops) != 65 || work.Ops[0].Kind == OpBoard || len(work.Start) != 10 {
			t.Fatalf("seed %d: %d ops, first kind %d", seed, len(work.Ops), work.Ops[0].Kind)
		}
		live, next := 10, 10
		voided := []int{}
		for _, op := range work.Ops {
			switch op.Kind {
			case OpWeigh:
				live++
				next++
			case OpVoid:
				if op.Target < 0 || op.Target >= next || slices.Contains(voided, op.Target) {
					t.Fatalf("seed %d: void of delivery %d", seed, op.Target)
				}
				voided = append(voided, op.Target)
				live--
			}
		}
		if live < 0 {
			t.Fatalf("seed %d: negative live count", seed)
		}
	}
}

func TestSimulatedWorldTheViewCostsLessInAllWhenBoardsOutnumberUpdates(t *testing.T) {
	without, _ := armRun("a", false)
	with, _ := armRun("b", true)
	if without == with {
		t.Fatal("the arms printed the same block")
	}
	for _, view := range []bool{false, true} {
		w := sim.NewWorld(exampleSeed, sim.Options{})
		work := Draw(w.Stream("workload"), exampleStart, exampleUpdates, exampleBoards)
		out, err := Run(w.Disk("centre"), w.Log, Config{View: view, Work: work})
		if err != nil || out.Wrong != 0 || out.Boards != exampleBoards || out.Updates != exampleUpdates {
			t.Fatalf("view %v: %+v, %v", view, out, err)
		}
	}
}
