package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

// fakeDisk keeps pages in memory with a durable copy and an unsynced buffer. The operation numbered failAt
// returns ErrCrashed and throws the buffer away, as a crash that keeps none of the unsynced writes would.
type fakeDisk struct {
	durable map[int64][]byte
	buf     map[int64][]byte
	ops     int
	failAt  int // 0 never fails
	syncs   int
	trail   *[]string
}

func newFakeDisk() *fakeDisk {
	return &fakeDisk{durable: map[int64][]byte{}, buf: map[int64][]byte{}}
}

func (d *fakeDisk) step(name string) error {
	d.ops++
	if d.failAt != 0 && d.ops == d.failAt {
		d.buf = map[int64][]byte{}
		return sim.ErrCrashed
	}
	if d.trail != nil {
		*d.trail = append(*d.trail, name)
	}
	return nil
}

func (d *fakeDisk) Write(page int64, data []byte) error {
	if err := d.step("write"); err != nil {
		return err
	}
	d.buf[page] = slices.Clone(data)
	return nil
}

func (d *fakeDisk) Read(page int64) ([]byte, bool, error) {
	if err := d.step("read"); err != nil {
		return nil, false, err
	}
	if b, ok := d.buf[page]; ok {
		return slices.Clone(b), true, nil
	}
	b, ok := d.durable[page]
	return slices.Clone(b), ok, nil
}

func (d *fakeDisk) Sync() error {
	if err := d.step("sync"); err != nil {
		return err
	}
	for _, p := range sim.SortedKeys(d.buf) {
		d.durable[p] = d.buf[p]
	}
	d.buf = map[int64][]byte{}
	d.syncs++
	return nil
}

func (d *fakeDisk) Durable() map[int64][]byte {
	out := map[int64][]byte{}
	for _, p := range sim.SortedKeys(d.durable) {
		out[p] = slices.Clone(d.durable[p])
	}
	return out
}

type fakeNet struct {
	handlers map[string]sim.Handler
	sent     []any
	disk     *fakeDisk
	atSend   []int // disk syncs completed when each message was sent
}

func (n *fakeNet) AddNode(name string, h sim.Handler) { n.handlers[name] = h }

func (n *fakeNet) Send(_, _ string, msg any) {
	n.sent = append(n.sent, msg)
	n.atSend = append(n.atSend, n.disk.syncs)
}

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

func newBoard(cfg Config) (*board, *fakeDisk, *fakeNet, *fakeMarker) {
	d := newFakeDisk()
	n := &fakeNet{handlers: map[string]sim.Handler{}, disk: d}
	m := &fakeMarker{}
	return &board{net: n, mark: m, disk: d, snap: d, cfg: cfg, out: &Outcome{}, next: logBase}, d, n, m
}

func page(d *fakeDisk, p int64) string { return string(d.durable[p]) }

func TestPlainBoardWritesAndSyncsEachRecordInTurn(t *testing.T) {
	b, d, n, _ := newBoard(Config{})
	b.Receive(deskNode, setScene{N: 4})
	if page(d, 1) != "4" || page(d, 2) != "4" || page(d, 3) != "4" || d.syncs != 3 {
		t.Fatalf("pages %q %q %q, %d syncs", page(d, 1), page(d, 2), page(d, 3), d.syncs)
	}
	if len(n.sent) != 1 || n.sent[0] != (sceneAck{N: 4}) || n.atSend[0] != 3 {
		t.Fatalf("sent %v after %v syncs", n.sent, n.atSend)
	}
}

func TestPlainBoardCrashBetweenRecordsLeavesAPartialUpdate(t *testing.T) {
	b, d, n, _ := newBoard(Config{})
	b.Receive(deskNode, setScene{N: 1})
	d.failAt = d.ops + 3 // the second record's write of scene 2 fails
	b.Receive(deskNode, setScene{N: 2})
	state, _ := look(d.Durable(), false)
	if state != [3]int64{2, 1, 1} || len(n.sent) != 1 {
		t.Fatalf("state %v, %d messages sent", state, len(n.sent))
	}
}

func TestLoggedBoardAcknowledgesOnlyAfterTheCommitRecordIsSynced(t *testing.T) {
	b, d, n, m := newBoard(Config{WAL: true})
	b.Receive(deskNode, setScene{N: 2})
	if len(n.sent) != 1 || n.atSend[0] != 2 {
		t.Fatalf("acknowledged after %v syncs, want 2", n.atSend)
	}
	if page(d, logBase) != "U,2,1,2" || page(d, logBase+3) != "C,2" || b.next != logBase+4 {
		t.Fatalf("log %q ... %q, next %d", page(d, logBase), page(d, logBase+3), b.next)
	}
	if page(d, 1) != "" {
		t.Fatal("a record page was synced; the log should let the pages stay unsynced")
	}
	for _, tag := range []string{"board:log", "board:commit", "board:apply"} {
		if !slices.Contains(m.tags, tag) {
			t.Errorf("missing mark %s in %v", tag, m.tags)
		}
	}
}

func TestLoggedBoardCrashBeforeTheCommitSyncLeavesNothingToRedo(t *testing.T) {
	b, d, n, _ := newBoard(Config{WAL: true})
	d.failAt = 6 // the commit record's sync
	b.Receive(deskNode, setScene{N: 1})
	if len(n.sent) != 0 {
		t.Fatal("scene acknowledged without a durable commit record")
	}
	b.Restart()
	c := b.out.Checks[0]
	if c.State != [3]int64{} || c.Redone != 0 || c.Dropped != 1 {
		t.Fatalf("%+v", c)
	}
}

func TestRecoveryRedoesACommittedUpdateWhosePagesNeverReachedTheDisk(t *testing.T) {
	b, d, _, m := newBoard(Config{WAL: true})
	b.Receive(deskNode, setScene{N: 5})
	d.buf = map[int64][]byte{} // the crash loses the unsynced page writes
	b.next = 0
	b.Restart()
	c := b.out.Checks[0]
	if c.State != [3]int64{5, 5, 5} || c.Redone != 1 || c.Dropped != 0 || b.next != logBase+4 {
		t.Fatalf("%+v, next %d", c, b.next)
	}
	if !slices.Contains(m.tags, "board:recovered") {
		t.Fatal("no recovered mark")
	}
}

func TestCrashDuringRecoveryLeavesTheNextRestartToFinish(t *testing.T) {
	b, d, _, _ := newBoard(Config{WAL: true})
	b.Receive(deskNode, setScene{N: 3})
	d.buf = map[int64][]byte{}
	d.failAt = d.ops + 7 // the second redo write, after the five log reads and the first write
	b.Restart()
	if len(b.out.Checks) != 0 {
		t.Fatal("a recovery that crashed recorded a look")
	}
	d.failAt = 0
	b.Restart()
	if len(b.out.Checks) != 1 || b.out.Checks[0].State != [3]int64{3, 3, 3} {
		t.Fatalf("%+v", b.out.Checks)
	}
}

func TestScanStopsAtTheFirstMissingPageAndDropsUnfinishedUpdates(t *testing.T) {
	pages := map[int64][]byte{
		logBase:     encodeUpdate(1, 1, 1),
		logBase + 1: encodeUpdate(1, 2, 1),
		logBase + 2: encodeUpdate(1, 3, 1),
		logBase + 3: encodeCommit(1),
		logBase + 4: encodeUpdate(2, 1, 2), // an update with no commit record
		logBase + 6: encodeCommit(9),       // beyond a missing page: never reached
	}
	p, err := scan(func(page int64) ([]byte, bool, error) { d, ok := pages[page]; return d, ok, nil })
	if err != nil || len(p.redo) != 1 || p.redo[0].txn != 1 || p.dropped != 1 || p.next != logBase+5 {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestACommitWithoutAllItsUpdatesIsNotRedone(t *testing.T) {
	pages := map[int64][]byte{logBase: encodeUpdate(1, 1, 1), logBase + 1: encodeCommit(1)}
	p, _ := scan(func(page int64) ([]byte, bool, error) { d, ok := pages[page]; return d, ok, nil })
	if len(p.redo) != 0 || p.dropped != 1 {
		t.Fatalf("%+v", p)
	}
}

func TestADamagedLogPageEndsTheScan(t *testing.T) {
	pages := map[int64][]byte{logBase: []byte("garbage")}
	p, _ := scan(func(page int64) ([]byte, bool, error) { d, ok := pages[page]; return d, ok, nil })
	if p.next != logBase || len(p.redo) != 0 {
		t.Fatalf("%+v", p)
	}
	if _, ok := decode([]byte("U,1,9,1")); ok {
		t.Fatal("a record number out of range was accepted")
	}
}

func TestRecordsRoundTrip(t *testing.T) {
	u, ok := decode(encodeUpdate(7, 2, 40))
	if !ok || u.commit || u.txn != 7 || u.rec != 2 || u.value != 40 {
		t.Fatalf("%+v", u)
	}
	c, ok := decode(encodeCommit(7))
	if !ok || !c.commit || c.txn != 7 {
		t.Fatalf("%+v", c)
	}
}

func TestSimulatedWorldTearsTheUpdateWithoutALogAndKeepsItWholeWith(t *testing.T) {
	without, _ := Scenario(exampleSeed, Config{})
	if Correct(*without) || without.Checks[0].State != [3]int64{3, 2, 2} {
		t.Fatalf("without a log: %+v", without.Checks)
	}
	with, _ := Scenario(exampleSeed, Config{WAL: true})
	if !Correct(*with) || !with.Checks[0].Restart || with.Checks[len(with.Checks)-1].State != [3]int64{3, 3, 3} {
		t.Fatalf("with a log: %+v", with.Checks)
	}
}

// Recovery replays every committed update from the start of the log, even those whose pages were already
// written; repeating them changes nothing, which is why the simple full replay is correct.
func TestRecoveryReplaysEveryCommittedUpdateAndRepeatingItChangesNothing(t *testing.T) {
	b, _, _, _ := newBoard(Config{WAL: true})
	b.Receive(deskNode, setScene{N: 1})
	b.Receive(deskNode, setScene{N: 2})
	b.Restart()
	b.Restart()
	for _, c := range b.out.Checks {
		if c.Redone != 2 || c.State != [3]int64{2, 2, 2} {
			t.Fatalf("%+v", c)
		}
	}
}
