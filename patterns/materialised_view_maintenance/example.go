package main

import (
	"errors"
	"strconv"
	"strings"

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

// Materials are the categories the board totals; a delivery is one material and a weight in kilos.
var Materials = []string{"glass", "paper", "metal", "plastic", "textile"}

const (
	// RowsPerPage is how many deliveries one delivery page holds.
	RowsPerPage = 8
	// pages: delivery page p lives on page number p; the stored totals live on viewPage.
	viewPage = 100000

	voidPerThousand = 100 // share of updates that void an earlier delivery instead of adding one
	maxKg           = 50
)

// Row is one delivery.
type Row struct {
	Material int
	Kg       int64
}

// Operation kinds.
const (
	OpWeigh = iota // add a delivery
	OpVoid         // void an earlier delivery, which was entered by mistake
	OpBoard        // show the board of totals
)

// Op is one thing that happens at the centre. Target is the delivery a void cancels.
type Op struct {
	Kind     int
	Row      Row
	Target   int
	Material int
}

// Workload is the deliveries on record at the start and then the operations, in order.
type Workload struct {
	Start []Row
	Ops   []Op
}

func drawRow(r *sim.Rand) Row {
	return Row{Material: r.Pick(len(Materials)), Kg: r.Between(1, maxKg)}
}

// Draw makes a workload from the world's workload stream: start deliveries on record, then updates and reads
// in a shuffled order whose first operation is an update. An update voids a live delivery with probability 0.1.
func Draw(r *sim.Rand, start, updates, reads int) Workload {
	w := Workload{Start: make([]Row, start)}
	for i := range w.Start {
		w.Start[i] = drawRow(r)
	}
	kinds := make([]int, 0, updates+reads)
	for i := 0; i < updates+reads; i++ {
		kind := OpBoard
		if i < updates {
			kind = OpWeigh
		}
		kinds = append(kinds, kind)
	}
	r.Shuffle(len(kinds), func(i, j int) { kinds[i], kinds[j] = kinds[j], kinds[i] })
	for i, k := range kinds {
		if k == OpWeigh {
			kinds[0], kinds[i] = kinds[i], kinds[0]
			break
		}
	}
	live := make([]int, start)
	for i := range live {
		live[i] = i
	}
	next := start
	for _, k := range kinds {
		switch {
		case k == OpBoard:
			w.Ops = append(w.Ops, Op{Kind: OpBoard})
		case r.PerThousand(voidPerThousand) && len(live) > 0:
			at := r.Pick(len(live))
			w.Ops = append(w.Ops, Op{Kind: OpVoid, Target: live[at]})
			live = append(live[:at], live[at+1:]...)
		default:
			w.Ops = append(w.Ops, Op{Kind: OpWeigh, Row: drawRow(r)})
			live = append(live, next)
			next++
		}
	}
	return w
}

// Config chooses whether the board's totals are kept in a stored view or recomputed from every delivery page.
type Config struct {
	View bool
	Work Workload
}

func (c Config) validate() error {
	switch {
	case len(c.Work.Start) < 1:
		return errors.New("materialised_view_maintenance: no deliveries at the start")
	case len(c.Work.Ops) < 1:
		return errors.New("materialised_view_maintenance: no operations")
	}
	return nil
}

// Outcome is what the run cost and whether every board showed the right totals.
type Outcome struct {
	Boards    int
	Updates   int
	BoardOps  int64 // disk reads and writes made by the board views
	UpdateOps int64 // disk reads and writes made by weighings and voids
	Wrong     int   // boards that showed a total different from the true one
}

// Ops is every disk read and write after setup.
func (o Outcome) Ops() int64 { return o.BoardOps + o.UpdateOps }

func rowText(r Row) string { return strconv.Itoa(r.Material) + ":" + strconv.FormatInt(r.Kg, 10) }

func parseRow(s string) (Row, bool) {
	void := strings.HasPrefix(s, "-")
	m, kg, ok := strings.Cut(strings.TrimPrefix(s, "-"), ":")
	mi, err1 := strconv.Atoi(m)
	ki, err2 := strconv.ParseInt(kg, 10, 64)
	return Row{Material: mi, Kg: ki}, ok && !void && err1 == nil && err2 == nil
}

func totalsText(t []int64) string {
	parts := make([]string, len(t))
	for i, v := range t {
		parts[i] = strconv.FormatInt(v, 10)
	}
	return strings.Join(parts, ",")
}

func parseTotals(s string) []int64 {
	t := make([]int64, len(Materials))
	for i, p := range strings.Split(s, ",") {
		if i < len(t) {
			t[i], _ = strconv.ParseInt(p, 10, 64)
		}
	}
	return t
}

// setup writes the deliveries on record and, with the view, the totals.
func setup(disk Disk, cfg Config) error {
	var pages [][]string
	totals := make([]int64, len(Materials))
	for i, r := range cfg.Work.Start {
		if i%RowsPerPage == 0 {
			pages = append(pages, nil)
		}
		pages[len(pages)-1] = append(pages[len(pages)-1], rowText(r))
		totals[r.Material] += r.Kg
	}
	for p, rows := range pages {
		if err := disk.Write(int64(p), []byte(strings.Join(rows, ";"))); err != nil {
			return err
		}
	}
	if cfg.View {
		if err := disk.Write(viewPage, []byte(totalsText(totals))); err != nil {
			return err
		}
	}
	return disk.Sync()
}

// Run sets up the centre, then performs each operation in order.
func Run(disk Disk, mark Marker, cfg Config) (Outcome, error) {
	if err := cfg.validate(); err != nil {
		return Outcome{}, err
	}
	if err := setup(disk, cfg); err != nil {
		return Outcome{}, err
	}
	c := &centre{disk: &counted{Disk: disk}, mark: mark, cfg: cfg, next: len(cfg.Work.Start), truth: make([]int64, len(Materials))}
	for _, r := range cfg.Work.Start {
		c.truth[r.Material] += r.Kg
	}
	return c.run()
}

// counted counts the reads and writes made through it.
type counted struct {
	Disk
	ops int64
}

func (c *counted) Read(page int64) ([]byte, bool, error) {
	c.ops++
	return c.Disk.Read(page)
}

func (c *counted) Write(page int64, data []byte) error {
	c.ops++
	return c.Disk.Write(page, data)
}
