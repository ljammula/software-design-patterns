package main

import (
	"errors"

	"github.com/ljammula/software-design-patterns/sim"
)

// Disk is the page store the example needs.
type Disk interface {
	Write(page int64, data []byte) error
	Read(page int64) ([]byte, bool, error)
	Sync() error
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Table is a table of unsigned 32-bit numbers, kept column by column here for convenience: Cols[j][i] is
// column j of row i. Where a layout puts the numbers on disk is the layout's business.
type Table struct {
	Rows int
	Cols [][]uint32
}

const (
	groupRows  = 8       // rows in a heat: they share a value in a column of the first kind
	manyValues = 1000000 // values a column of the third or fourth kind takes
)

// Draw makes a table from the world's workload stream. Columns come in a repeating pattern of four:
// the first of each four is the row number divided by 8, so it repeats in runs of 8; the second is the row
// number modulo 8, which never repeats twice in a row; the third and the fourth take one of a million at random.
func Draw(r *sim.Rand, rows, cols int) Table {
	t := Table{Rows: rows, Cols: make([][]uint32, cols)}
	for j := range t.Cols {
		t.Cols[j] = make([]uint32, rows)
		for i := range t.Cols[j] {
			switch j % 4 {
			case 0:
				t.Cols[j][i] = uint32(i / groupRows)
			case 1:
				t.Cols[j][i] = uint32(i % groupRows)
			default:
				t.Cols[j][i] = uint32(r.Pick(manyValues))
			}
		}
	}
	return t
}

// Query is one aggregate and one fetch of whole rows. The aggregate adds up column AggCol over the rows
// From to To-1; the fetch reads every column of each row in Fetch.
type Query struct {
	AggCol   int
	From, To int
	Fetch    []int
}

// DrawQuery makes a query from the world's workload stream: the aggregate adds up the last column over
// a run of rows holding sharePerThousand in every thousand of the table, starting at a uniform row, and the
// fetch reads fetches rows drawn uniformly.
func DrawQuery(r *sim.Rand, t Table, sharePerThousand int64, fetches int) Query {
	n := max(1, t.Rows*int(sharePerThousand)/1000)
	from := int(r.Between(0, int64(t.Rows-n)))
	q := Query{AggCol: len(t.Cols) - 1, From: from, To: from + n, Fetch: make([]int, fetches)}
	for i := range q.Fetch {
		q.Fetch[i] = r.Pick(t.Rows)
	}
	return q
}

// Config chooses the layout.
type Config struct {
	Column    bool // one file for each column, with repeats stored once; otherwise whole rows packed in pages
	PageBytes int
	Table     Table
	Query     Query
}

func (c Config) validate() error {
	t, q := c.Table, c.Query
	switch {
	case t.Rows < 1 || len(t.Cols) < 1:
		return errors.New("column_storage: the table needs rows and columns")
	case c.PageBytes < 4*len(t.Cols) || c.PageBytes < pairBytes:
		return errors.New("column_storage: a page must hold at least one whole row")
	case q.AggCol < 0 || q.AggCol >= len(t.Cols):
		return errors.New("column_storage: the aggregate names a column the table lacks")
	case q.From < 0 || q.To <= q.From || q.To > t.Rows:
		return errors.New("column_storage: the aggregate needs 0 <= From < To <= Rows")
	}
	for _, col := range t.Cols {
		if len(col) != t.Rows {
			return errors.New("column_storage: every column needs one value for each row")
		}
	}
	for _, i := range q.Fetch {
		if i < 0 || i >= t.Rows {
			return errors.New("column_storage: a fetched row is outside the table")
		}
	}
	return nil
}

// Outcome is what the table cost to store and what the two queries cost to answer.
type Outcome struct {
	StoredBytes int64 // bytes written to lay the table out
	AggBytes    int64 // bytes read by the aggregate
	FetchBytes  int64 // bytes read by the fetch of whole rows
	Compressed  int   // columns stored as runs
	Wrong       int   // answers that differ from the table's own
}

// layout is the structure under test.
type layout interface {
	sum(col, from, to int) (uint64, error)
	row(i int) ([]uint32, error)
}

// Run lays the table out, then runs the aggregate and the fetch, counting the bytes each reads.
func Run(disk Disk, mark Marker, cfg Config) (Outcome, error) {
	if err := cfg.validate(); err != nil {
		return Outcome{}, err
	}
	d := &counted{Disk: disk}
	var l layout
	var err error
	if cfg.Column {
		l, err = newColumns(d, cfg.PageBytes, cfg.Table, mark)
	} else {
		l, err = newRows(d, cfg.PageBytes, cfg.Table)
	}
	if err != nil {
		return Outcome{}, err
	}
	out := Outcome{StoredBytes: d.written}
	if c, ok := l.(*columns); ok {
		out.Compressed = c.compressed
	}
	mark.Mark("store", "table_written")
	if err := aggregate(l, d, cfg, &out, mark); err != nil {
		return Outcome{}, err
	}
	return out, fetch(l, d, cfg, &out, mark)
}

func aggregate(l layout, d *counted, cfg Config, out *Outcome, mark Marker) error {
	mark.Mark("client", "column_summed")
	before := d.read
	got, err := l.sum(cfg.Query.AggCol, cfg.Query.From, cfg.Query.To)
	if err != nil {
		return err
	}
	out.AggBytes = d.read - before
	want := uint64(0)
	for _, v := range cfg.Table.Cols[cfg.Query.AggCol][cfg.Query.From:cfg.Query.To] {
		want += uint64(v)
	}
	if got != want {
		out.Wrong++
	}
	return nil
}

func fetch(l layout, d *counted, cfg Config, out *Outcome, mark Marker) error {
	mark.Mark("client", "rows_fetched")
	before := d.read
	for _, i := range cfg.Query.Fetch {
		got, err := l.row(i)
		if err != nil {
			return err
		}
		for j, v := range got {
			if j >= len(cfg.Table.Cols) || v != cfg.Table.Cols[j][i] {
				out.Wrong++
				break
			}
		}
		if len(got) != len(cfg.Table.Cols) {
			out.Wrong++
		}
	}
	out.FetchBytes = d.read - before
	return nil
}

// counted counts the bytes written to disk and the bytes read from it.
type counted struct {
	Disk
	read, written int64
}

func (c *counted) Read(page int64) ([]byte, bool, error) {
	data, ok, err := c.Disk.Read(page)
	c.read += int64(len(data))
	return data, ok, err
}

func (c *counted) Write(page int64, data []byte) error {
	c.written += int64(len(data))
	return c.Disk.Write(page, data)
}
