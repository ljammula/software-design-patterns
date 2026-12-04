package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type fakeDisk struct {
	pages  map[int64][]byte
	reads  []int64
	writes []int64
	syncs  int
	// lose hides a page from reads once it has been written, to model a store that drops a write
	lose func(page int64) bool
	// corrupt changes the bytes a read returns, to model a page that comes back wrong
	corrupt func(data []byte) []byte
}

func newFakeDisk() *fakeDisk { return &fakeDisk{pages: map[int64][]byte{}} }

func (d *fakeDisk) Write(page int64, data []byte) error {
	d.writes = append(d.writes, page)
	d.pages[page] = append([]byte(nil), data...)
	return nil
}

func (d *fakeDisk) Read(page int64) ([]byte, bool, error) {
	d.reads = append(d.reads, page)
	if d.lose != nil && d.lose(page) {
		return nil, false, nil
	}
	data, ok := d.pages[page]
	if d.corrupt != nil && ok {
		data = d.corrupt(data)
	}
	return data, ok, nil
}

func (d *fakeDisk) Sync() error { d.syncs++; return nil }

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

// smallTable has 40 rows of three columns: a repeating one, a counter and a scrambled one.
func smallTable() Table {
	t := Table{Rows: 40, Cols: [][]uint32{make([]uint32, 40), make([]uint32, 40), make([]uint32, 40)}}
	for i := 0; i < 40; i++ {
		t.Cols[0][i] = uint32(i / 10)
		t.Cols[1][i] = uint32(i)
		t.Cols[2][i] = uint32(i*7919) % 1000
	}
	return t
}

// smallConfig has pages of 64 bytes: 5 rows of three numbers, 16 plain numbers or 8 runs.
func smallConfig(column bool, from, to int, fetch ...int) Config {
	return Config{Column: column, PageBytes: 64, Table: smallTable(), Query: Query{AggCol: 2, From: from, To: to, Fetch: fetch}}
}

func TestBothLayoutsGiveTheSameAnswers(t *testing.T) {
	for _, column := range []bool{false, true} {
		out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(column, 3, 33, 0, 17, 39, 5))
		if err != nil || out.Wrong != 0 {
			t.Fatalf("column=%v: %+v, %v", column, out, err)
		}
	}
}

func TestEveryRangeAndRowIsRight(t *testing.T) {
	for _, column := range []bool{false, true} {
		for from := 0; from < 40; from += 7 {
			for to := from + 1; to <= 40; to += 9 {
				out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(column, from, to, from, to-1))
				if err != nil || out.Wrong != 0 {
					t.Fatalf("column=%v range %d-%d: %+v, %v", column, from, to, out, err)
				}
			}
		}
	}
}

func TestRowsReadEveryColumnOfTheRowsInTheRange(t *testing.T) {
	d := newFakeDisk()
	if _, err := Run(d, &fakeMarker{}, smallConfig(false, 0, 10)); err != nil {
		t.Fatal(err)
	}
	if want := []int64{0, 1}; !slices.Equal(d.reads, want) { // rows 0-4 and 5-9, five rows to a page
		t.Fatalf("pages read %v, want %v", d.reads, want)
	}
}

func TestColumnsReadOnlyTheNamedColumn(t *testing.T) {
	d := newFakeDisk()
	if _, err := Run(d, &fakeMarker{}, smallConfig(true, 0, 10)); err != nil {
		t.Fatal(err)
	}
	if len(d.reads) != 1 { // ten scrambled numbers fit on one page of sixteen
		t.Fatalf("pages read %v, want one page of the last column", d.reads)
	}
	for _, p := range d.reads {
		if p/colStride != 3 {
			t.Fatalf("page %d is not in the third column's file", p)
		}
	}
}

func TestAWholeRowNeedsOnePagePerColumnWithColumnsAndOneWithRows(t *testing.T) {
	rows := newFakeDisk()
	if _, err := Run(rows, &fakeMarker{}, smallConfig(false, 0, 1, 22)); err != nil {
		t.Fatal(err)
	}
	cols := newFakeDisk()
	if _, err := Run(cols, &fakeMarker{}, smallConfig(true, 0, 1, 22)); err != nil {
		t.Fatal(err)
	}
	// each layout reads one page for the aggregate and then those for the row
	if len(rows.reads) != 2 || len(cols.reads) != 4 {
		t.Fatalf("rows read %v, columns read %v", rows.reads, cols.reads)
	}
}

func TestOnlyColumnsThatShrinkAreStoredAsRuns(t *testing.T) {
	out, err := Run(newFakeDisk(), &fakeMarker{}, smallConfig(true, 0, 5))
	if err != nil || out.Compressed != 1 {
		t.Fatalf("compressed %d columns, want 1 (the repeating one): %v", out.Compressed, err)
	}
	runs := runsOf([]uint32{4, 4, 4, 9, 4, 4})
	if len(runs) != 3 || runs[0] != (run{4, 3}) || runs[2] != (run{4, 2}) {
		t.Fatalf("runs %+v", runs)
	}
}

func TestARunLongerThanAPageStillDecodes(t *testing.T) {
	tbl := Table{Rows: 500, Cols: [][]uint32{make([]uint32, 500)}} // one value repeated all the way down
	for i := range tbl.Cols[0] {
		tbl.Cols[0][i] = 7
	}
	cfg := Config{Column: true, PageBytes: 64, Table: tbl, Query: Query{AggCol: 0, From: 100, To: 400, Fetch: []int{0, 499}}}
	out, err := Run(newFakeDisk(), &fakeMarker{}, cfg)
	if err != nil || out.Wrong != 0 || out.Compressed != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
}

func TestAPageThatReturnsNothingIsAnErrorNotASilentWrongAnswer(t *testing.T) {
	for _, column := range []bool{false, true} {
		d := newFakeDisk()
		d.lose = func(int64) bool { return true }
		if _, err := Run(d, &fakeMarker{}, smallConfig(column, 0, 10, 3)); err == nil {
			t.Errorf("column=%v: a lost page was not noticed", column)
		}
	}
}

func TestAPageThatComesBackChangedShowsAsAWrongAnswer(t *testing.T) {
	for _, column := range []bool{false, true} {
		d := newFakeDisk()
		d.corrupt = func(data []byte) []byte {
			out := append([]byte(nil), data...)
			out[3] ^= 0x40 // changes the first number on the page
			return out
		}
		out, err := Run(d, &fakeMarker{}, smallConfig(column, 0, 40, 0, 1, 2))
		if err != nil || out.Wrong == 0 {
			t.Errorf("column=%v: a changed page went unnoticed: %+v, %v", column, out, err)
		}
	}
}

func TestConfigIsValidated(t *testing.T) {
	good := smallConfig(true, 0, 5, 1)
	mutate := []func(*Config){
		func(c *Config) { c.PageBytes = 8 },
		func(c *Config) { c.Table.Rows = 0 },
		func(c *Config) { c.Table.Cols = nil },
		func(c *Config) { c.Table.Cols[1] = c.Table.Cols[1][:10] },
		func(c *Config) { c.Query.AggCol = 3 },
		func(c *Config) { c.Query.From = 5 },
		func(c *Config) { c.Query.To = 41 },
		func(c *Config) { c.Query.Fetch = []int{40} },
	}
	for i, m := range mutate {
		c := good
		c.Table = smallTable()
		c.Query.Fetch = slices.Clone(good.Query.Fetch)
		m(&c)
		if _, err := Run(newFakeDisk(), &fakeMarker{}, c); err == nil {
			t.Errorf("config %d was accepted", i)
		}
	}
}

func TestMarksNameTheStagesInOrder(t *testing.T) {
	for _, c := range []struct {
		column bool
		tags   []string
	}{
		{false, []string{"store:table_written", "client:column_summed", "client:rows_fetched"}},
		{true, []string{"store:column_compressed", "store:table_written", "client:column_summed", "client:rows_fetched"}},
	} {
		m := &fakeMarker{}
		if _, err := Run(newFakeDisk(), m, smallConfig(c.column, 0, 5, 1)); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(m.tags, c.tags) {
			t.Errorf("column=%v: marks %v, want %v", c.column, m.tags, c.tags)
		}
	}
}

func TestDrawMakesTheThreeKindsOfColumn(t *testing.T) {
	tbl := Draw(sim.NewWorld(1, sim.Options{}).Stream("workload"), 64, 4)
	for i := 0; i < 64; i++ {
		if tbl.Cols[0][i] != uint32(i/groupRows) || tbl.Cols[1][i] != uint32(i%groupRows) || tbl.Cols[2][i] >= manyValues || tbl.Cols[3][i] >= manyValues {
			t.Fatalf("row %d: %d %d %d %d", i, tbl.Cols[0][i], tbl.Cols[1][i], tbl.Cols[2][i], tbl.Cols[3][i])
		}
	}
}

func TestDrawQueryStaysInsideTheTable(t *testing.T) {
	tbl := Table{Rows: 1000, Cols: make([][]uint32, 5)}
	for seed := uint64(1); seed <= 100; seed++ {
		q := DrawQuery(sim.NewWorld(seed, sim.Options{}).Stream("workload"), tbl, 300, 20)
		if q.AggCol != 4 || q.To-q.From != 300 || q.From < 0 || q.To > 1000 || len(q.Fetch) != 20 {
			t.Fatalf("seed %d: %+v", seed, q)
		}
	}
}

func TestSimulatedWorldColumnsReadLessToAddUpAndMoreToFetch(t *testing.T) {
	run := func(column bool) Outcome {
		w := sim.NewWorld(exampleSeed, sim.Options{})
		tbl := Draw(w.Stream("workload"), exampleRows, exampleCols)
		q := DrawQuery(w.Stream("workload"), tbl, exampleShare, exampleFetches)
		out, err := Run(w.Disk("meet"), w.Log, Config{Column: column, PageBytes: examplePage, Table: tbl, Query: q})
		if err != nil || out.Wrong != 0 {
			t.Fatalf("column=%v: %+v, %v", column, out, err)
		}
		return out
	}
	rows, cols := run(false), run(true)
	if cols.AggBytes*4 >= rows.AggBytes {
		t.Errorf("aggregate bytes: rows %d, columns %d", rows.AggBytes, cols.AggBytes)
	}
	if cols.FetchBytes <= rows.FetchBytes {
		t.Errorf("fetch bytes: rows %d, columns %d", rows.FetchBytes, cols.FetchBytes)
	}
	if cols.StoredBytes >= rows.StoredBytes || cols.Compressed != exampleCols/4 {
		t.Errorf("stored: rows %d, columns %d, compressed columns %d", rows.StoredBytes, cols.StoredBytes, cols.Compressed)
	}
}
