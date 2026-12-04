package main

import (
	"encoding/binary"
	"errors"
	"sort"
)

const (
	valueBytes = 4
	pairBytes  = 8 // a run: a value and how many times it repeats
	colStride  = int64(1) << 20
)

var errShortPage = errors.New("column_storage: a page came back short")

func put32(b []byte, v uint32) { binary.BigEndian.PutUint32(b, v) }
func get32(b []byte) uint32    { return binary.BigEndian.Uint32(b) }

// rows packs whole rows, column after column, into pages: page p holds rows p * perPage on.
type rows struct {
	disk    Disk
	cols    int
	pageLen int
	perPage int
}

func newRows(d Disk, pageBytes int, t Table) (*rows, error) {
	r := &rows{disk: d, cols: len(t.Cols), pageLen: pageBytes, perPage: pageBytes / (valueBytes * len(t.Cols))}
	for p := 0; p*r.perPage < t.Rows; p++ {
		b := make([]byte, pageBytes)
		for i := p * r.perPage; i < min(t.Rows, (p+1)*r.perPage); i++ {
			for j := range t.Cols {
				put32(b[((i%r.perPage)*r.cols+j)*valueBytes:], t.Cols[j][i])
			}
		}
		if err := d.Write(int64(p), b); err != nil {
			return nil, err
		}
	}
	return r, d.Sync()
}

func (r *rows) page(i int) ([]byte, error) {
	b, _, err := r.disk.Read(int64(i / r.perPage))
	if err == nil && len(b) < r.pageLen {
		err = errShortPage
	}
	return b, err
}

func (r *rows) value(page []byte, i, col int) uint32 {
	return get32(page[((i%r.perPage)*r.cols+col)*valueBytes:])
}

// sum reads every page that holds a row of the range, and with it every column of those rows.
func (r *rows) sum(col, from, to int) (uint64, error) {
	total := uint64(0)
	for p := from / r.perPage; p <= (to-1)/r.perPage; p++ {
		b, err := r.page(p * r.perPage)
		if err != nil {
			return 0, err
		}
		for i := max(from, p*r.perPage); i < min(to, (p+1)*r.perPage); i++ {
			total += uint64(r.value(b, i, col))
		}
	}
	return total, nil
}

func (r *rows) row(i int) ([]uint32, error) {
	b, err := r.page(i)
	if err != nil {
		return nil, err
	}
	out := make([]uint32, r.cols)
	for j := range out {
		out[j] = r.value(b, i, j)
	}
	return out, nil
}

// columnFile is one column's pages. first[p] is the first row on page p. A column is stored as runs
// when that takes fewer bytes than the plain values.
type columnFile struct {
	base  int64
	first []int
	runs  bool
}

// columns keeps each column in its own file, so a query reads only the columns it names.
type columns struct {
	disk       Disk
	pageLen    int
	rows       int
	files      []columnFile
	compressed int
}

type run struct {
	value uint32
	count uint32
}

func runsOf(values []uint32) []run {
	var out []run
	for _, v := range values {
		if n := len(out); n > 0 && out[n-1].value == v {
			out[n-1].count++
			continue
		}
		out = append(out, run{value: v, count: 1})
	}
	return out
}

func newColumns(d Disk, pageBytes int, t Table, mark Marker) (*columns, error) {
	c := &columns{disk: d, pageLen: pageBytes, rows: t.Rows}
	for j, values := range t.Cols {
		f := columnFile{base: int64(j+1) * colStride}
		runs := runsOf(values)
		f.runs = pairBytes*len(runs) < valueBytes*len(values)
		var err error
		if f.runs {
			f.first, err = c.writeRuns(f, runs)
			c.compressed++
			if c.compressed == 1 {
				mark.Mark("store", "column_compressed")
			}
		} else {
			f.first, err = c.writeValues(f, values)
		}
		if err != nil {
			return nil, err
		}
		c.files = append(c.files, f)
	}
	return c, d.Sync()
}

func (c *columns) writeValues(f columnFile, values []uint32) ([]int, error) {
	per := c.pageLen / valueBytes
	var first []int
	for p := 0; p*per < len(values); p++ {
		b := make([]byte, c.pageLen)
		for i := p * per; i < min(len(values), (p+1)*per); i++ {
			put32(b[(i%per)*valueBytes:], values[i])
		}
		first = append(first, p*per)
		if err := c.disk.Write(f.base+int64(p), b); err != nil {
			return nil, err
		}
	}
	return first, nil
}

func (c *columns) writeRuns(f columnFile, runs []run) ([]int, error) {
	per := c.pageLen / pairBytes
	var first []int
	row := 0
	for p := 0; p*per < len(runs); p++ {
		b := make([]byte, c.pageLen)
		first = append(first, row)
		for i := p * per; i < min(len(runs), (p+1)*per); i++ {
			put32(b[(i%per)*pairBytes:], runs[i].value)
			put32(b[(i%per)*pairBytes+valueBytes:], runs[i].count)
			row += int(runs[i].count)
		}
		if err := c.disk.Write(f.base+int64(p), b); err != nil {
			return nil, err
		}
	}
	return first, nil
}

// pageOf is the page of file f that holds row i.
func (f columnFile) pageOf(i int) int {
	return sort.Search(len(f.first), func(p int) bool { return f.first[p] > i }) - 1
}

// load reads page p of the column and returns the row the page starts at and the values of its rows.
func (c *columns) load(f columnFile, p int) (int, []uint32, error) {
	b, _, err := c.disk.Read(f.base + int64(p))
	if err != nil {
		return 0, nil, err
	}
	if len(b) < c.pageLen {
		return 0, nil, errShortPage
	}
	end := c.rows
	if p+1 < len(f.first) {
		end = f.first[p+1]
	}
	n := end - f.first[p]
	if f.runs {
		return f.first[p], decodeRuns(b, n), nil
	}
	return f.first[p], decodeValues(b, n), nil
}

func decodeValues(b []byte, n int) []uint32 {
	out := make([]uint32, n)
	for i := range out {
		out[i] = get32(b[i*valueBytes:])
	}
	return out
}

// decodeRuns expands runs until n values are out; a run with count 0 is the empty end of the page.
func decodeRuns(b []byte, n int) []uint32 {
	out := make([]uint32, 0, n)
	for at := 0; len(out) < n && at+pairBytes <= len(b); at += pairBytes {
		count := get32(b[at+valueBytes:])
		if count == 0 {
			break
		}
		for ; count > 0 && len(out) < n; count-- {
			out = append(out, get32(b[at:]))
		}
	}
	return out
}

// sum reads only the pages of the one column that hold a row of the range.
func (c *columns) sum(col, from, to int) (uint64, error) {
	f := c.files[col]
	total := uint64(0)
	for p := f.pageOf(from); p < len(f.first) && f.first[p] < to; p++ {
		start, values, err := c.load(f, p)
		if err != nil {
			return 0, err
		}
		for i := max(from, start); i < min(to, start+len(values)); i++ {
			total += uint64(values[i-start])
		}
	}
	return total, nil
}

// row reads one page of every column.
func (c *columns) row(i int) ([]uint32, error) {
	out := make([]uint32, len(c.files))
	for j, f := range c.files {
		start, values, err := c.load(f, f.pageOf(i))
		if err != nil {
			return nil, err
		}
		if i-start >= len(values) {
			return nil, errShortPage
		}
		out[j] = values[i-start]
	}
	return out, nil
}
