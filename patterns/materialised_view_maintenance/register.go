package main

import "strings"

// centre handles the operations. truth is the total of the deliveries that are not voided, kept apart from
// anything on the disk, so a board can be checked against it.
type centre struct {
	disk   *counted
	mark   Marker
	cfg    Config
	next   int
	truth  []int64
	out    Outcome
	staged map[string]bool
}

func (c *centre) first(tag string) bool {
	if c.staged == nil {
		c.staged = map[string]bool{}
	}
	if c.staged[tag] {
		return false
	}
	c.staged[tag] = true
	return true
}

func (c *centre) run() (Outcome, error) {
	for _, op := range c.cfg.Work.Ops {
		before := c.disk.ops
		err := c.do(op)
		if err != nil {
			return c.out, err
		}
		if op.Kind == OpBoard {
			c.out.Boards++
			c.out.BoardOps += c.disk.ops - before
		} else {
			c.out.Updates++
			c.out.UpdateOps += c.disk.ops - before
		}
	}
	return c.out, nil
}

func (c *centre) do(op Op) error {
	switch op.Kind {
	case OpWeigh:
		return c.weigh(op.Row)
	case OpVoid:
		return c.void(op.Target)
	}
	return c.board()
}

// readPage returns a delivery page's rows; a page never written holds none.
func (c *centre) readPage(p int64) ([]string, error) {
	raw, ok, err := c.disk.Read(p)
	if err != nil || !ok || len(raw) == 0 {
		return nil, err
	}
	return strings.Split(string(raw), ";"), nil
}

func (c *centre) writePage(p int64, rows []string) error {
	return c.disk.Write(p, []byte(strings.Join(rows, ";")))
}

// adjust changes one material's stored total by delta kilos: a read and a write of the view page.
func (c *centre) adjust(material int, delta int64) error {
	if !c.cfg.View {
		return nil
	}
	if c.first("update_view") {
		c.mark.Mark("register", "update_view")
	}
	raw, _, err := c.disk.Read(viewPage)
	if err != nil {
		return err
	}
	t := parseTotals(string(raw))
	t[material] += delta
	return c.disk.Write(viewPage, []byte(totalsText(t)))
}

func (c *centre) weigh(r Row) error {
	if c.first("weigh") {
		c.mark.Mark("register", "weigh")
	}
	page := int64(c.next / RowsPerPage)
	rows, err := c.readPage(page)
	if err != nil {
		return err
	}
	if err := c.writePage(page, append(rows, rowText(r))); err != nil {
		return err
	}
	c.next++
	c.truth[r.Material] += r.Kg
	return c.adjust(r.Material, r.Kg)
}

func (c *centre) void(target int) error {
	if c.first("weigh") {
		c.mark.Mark("register", "weigh")
	}
	page := int64(target / RowsPerPage)
	rows, err := c.readPage(page)
	if err != nil {
		return err
	}
	r, _ := parseRow(rows[target%RowsPerPage])
	rows[target%RowsPerPage] = "-" + rows[target%RowsPerPage]
	if err := c.writePage(page, rows); err != nil {
		return err
	}
	c.truth[r.Material] -= r.Kg
	return c.adjust(r.Material, -r.Kg)
}

// board reads the totals: the stored view, or every delivery page added up.
func (c *centre) board() error {
	if c.first("board") {
		c.mark.Mark("register", "board")
	}
	totals := make([]int64, len(Materials))
	if c.cfg.View {
		raw, _, err := c.disk.Read(viewPage)
		if err != nil {
			return err
		}
		totals = parseTotals(string(raw))
	} else if err := c.scan(totals); err != nil {
		return err
	}
	for i, v := range totals {
		if v != c.truth[i] {
			c.out.Wrong++
			break
		}
	}
	return nil
}

// scan adds up every live delivery on every delivery page.
func (c *centre) scan(totals []int64) error {
	for p := int64(0); p*RowsPerPage < int64(c.next); p++ {
		rows, err := c.readPage(p)
		if err != nil {
			return err
		}
		for _, text := range rows {
			if r, ok := parseRow(text); ok {
				totals[r.Material] += r.Kg
			}
		}
	}
	return nil
}
