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

// PageEntries is how many attendance entries one register page shows.
const PageEntries = 4

// Page numbers: singer s lives on singerBase+s, entry i on entryBase+i, and, with the copy,
// the list of entry numbers that hold singer s's name on indexBase+s.
const (
	singerBase = 0
	entryBase  = 1000
	indexBase  = 5000
)

var (
	given  = []string{"Ada", "Bram", "Cora", "Dev", "Elin", "Finn", "Gita", "Hugo"}
	family = []string{"Quill", "Marsh", "Ode", "Lund", "Vale", "Ruiz", "Shaw", "Tran"}
	newFam = []string{"Reed", "Okoro", "Hale", "Berg", "Ito", "Moss", "Cruz", "Wynn"}
)

// Workload is what the choir does: who each entry belongs to, which entries each view shows, and
// which singer changes name.
type Workload struct {
	Singers int
	Owner   []int // the singer of each entry
	Starts  []int // the first entry of each register page shown
	Renamed int   // the singer who changes name
}

// Draw makes a workload from the world's workload stream. Every singer owns at least one entry.
func Draw(r *sim.Rand, singers, entries, views int) Workload {
	w := Workload{Singers: singers, Owner: make([]int, entries), Starts: make([]int, views)}
	for i := range w.Owner {
		w.Owner[i] = i % singers
	}
	r.Shuffle(len(w.Owner), func(i, j int) { w.Owner[i], w.Owner[j] = w.Owner[j], w.Owner[i] })
	for i := range w.Starts {
		w.Starts[i] = r.Pick(entries - PageEntries + 1)
	}
	w.Renamed = r.Pick(singers)
	return w
}

// Config chooses whether each entry carries a copy of the singer's name.
type Config struct {
	Copy bool
	Work Workload
}

func (c Config) validate() error {
	w := c.Work
	switch {
	case w.Singers < 1 || w.Singers > len(given):
		return errors.New("normalised_vs_denormalised: singers must be from 1 to " + strconv.Itoa(len(given)))
	case len(w.Owner) < PageEntries:
		return errors.New("normalised_vs_denormalised: fewer entries than one page shows")
	case len(w.Starts) < 1:
		return errors.New("normalised_vs_denormalised: no views")
	case w.Renamed < 0 || w.Renamed >= w.Singers:
		return errors.New("normalised_vs_denormalised: renamed singer out of range")
	}
	for _, o := range w.Owner {
		if o < 0 || o >= w.Singers {
			return errors.New("normalised_vs_denormalised: an entry names a singer who does not exist")
		}
	}
	for _, s := range w.Starts {
		if s < 0 || s+PageEntries > len(w.Owner) {
			return errors.New("normalised_vs_denormalised: a view starts outside the register")
		}
	}
	return nil
}

// Outcome is what the workload cost and whether every page showed the right names.
type Outcome struct {
	Views        int
	ViewReads    int64 // disk reads made by the views
	NameLookups  int64 // of those, reads of a singer's own page
	RenameReads  int64
	RenameWrites int64
	Reads        int64 // all disk reads after setup
	Writes       int64 // all disk writes after setup
	Copies       int   // entries that held the old name and were rewritten
	Stale        int   // names shown wrong: an old name after the rename, or any other wrong name
}

// Ops is every disk read and write after setup.
func (o Outcome) Ops() int64 { return o.Reads + o.Writes }

func oldName(s int) string { return given[s] + " " + family[s] }
func newName(s int) string { return given[s] + " " + newFam[s] }

// Run sets up the register, then shows each view's page; the singer changes name after half the views.
func Run(disk Disk, mark Marker, cfg Config) (Outcome, error) {
	if err := cfg.validate(); err != nil {
		return Outcome{}, err
	}
	if err := setup(disk, cfg); err != nil {
		return Outcome{}, err
	}
	reg := &register{disk: &counted{Disk: disk}, mark: mark, cfg: cfg}
	return reg.run()
}

func entryText(singer int, copyOf string) []byte {
	return []byte(strconv.Itoa(singer) + ";" + copyOf)
}

func parseEntry(raw []byte) (singer int, copyOf string, ok bool) {
	num, rest, found := strings.Cut(string(raw), ";")
	n, err := strconv.Atoi(num)
	return n, rest, found && err == nil
}

// setup writes the singers, the entries and, with the copy, each singer's list of entries.
func setup(disk Disk, cfg Config) error {
	w := cfg.Work
	for s := 0; s < w.Singers; s++ {
		if err := disk.Write(singerBase+int64(s), []byte(oldName(s))); err != nil {
			return err
		}
	}
	lists := make([][]string, w.Singers)
	for i, s := range w.Owner {
		copyOf := ""
		if cfg.Copy {
			copyOf = oldName(s)
			lists[s] = append(lists[s], strconv.Itoa(i))
		}
		if err := disk.Write(entryBase+int64(i), entryText(s, copyOf)); err != nil {
			return err
		}
	}
	for s, list := range lists {
		if cfg.Copy {
			if err := disk.Write(indexBase+int64(s), []byte(strings.Join(list, ","))); err != nil {
				return err
			}
		}
	}
	return disk.Sync()
}

// counted counts the reads and writes made through it.
type counted struct {
	Disk
	reads, writes int64
}

func (c *counted) Read(page int64) ([]byte, bool, error) {
	c.reads++
	return c.Disk.Read(page)
}

func (c *counted) Write(page int64, data []byte) error {
	c.writes++
	return c.Disk.Write(page, data)
}
