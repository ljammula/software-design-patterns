package main

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// register shows pages of entries and renames a singer.
type register struct {
	disk    *counted
	mark    Marker
	cfg     Config
	out     Outcome
	renamed bool
	marked  [4]bool // which stage marks were emitted: entries, lookups, renamed, copies
}

// first is true the first time it is called for a stage, so a long run marks each stage once.
func (r *register) first(slot int) bool {
	was := r.marked[slot]
	r.marked[slot] = true
	return !was
}

func (r *register) run() (Outcome, error) {
	views := len(r.cfg.Work.Starts)
	for i, start := range r.cfg.Work.Starts {
		if i == views/2 {
			if err := r.rename(); err != nil {
				return Outcome{}, err
			}
		}
		if err := r.show(start); err != nil {
			return Outcome{}, err
		}
	}
	r.out.Views = views
	r.out.Reads, r.out.Writes = r.disk.reads, r.disk.writes
	return r.out, nil
}

// show reads one page of entries and works out the name printed beside each.
func (r *register) show(start int) error {
	before := r.disk.reads
	if r.first(0) {
		r.mark.Mark("register", "entries_read")
	}
	singers := make([]int, PageEntries)
	copies := make([]string, PageEntries)
	for j := range singers {
		raw, ok, err := r.disk.Read(entryBase + int64(start+j))
		if err != nil {
			return err
		}
		s, c, good := parseEntry(raw)
		if !ok || !good {
			return errors.New("normalised_vs_denormalised: unreadable entry " + strconv.Itoa(start+j))
		}
		singers[j], copies[j] = s, c
	}
	shown := copies
	if !r.cfg.Copy {
		var err error
		if shown, err = r.lookNames(singers); err != nil {
			return err
		}
	}
	for j, s := range singers {
		if shown[j] != r.expected(s) {
			r.out.Stale++
		}
	}
	r.out.ViewReads += r.disk.reads - before
	return nil
}

// lookNames reads each distinct singer's page once and returns the name for every entry.
func (r *register) lookNames(singers []int) ([]string, error) {
	names := make([]string, len(singers))
	var seen []int
	var seenName []string
	for j, s := range singers {
		at := slices.Index(seen, s)
		if at < 0 {
			if r.first(1) {
				r.mark.Mark("register", "names_looked_up")
			}
			raw, ok, err := r.disk.Read(singerBase + int64(s))
			if err != nil || !ok {
				return nil, errors.Join(err, errors.New("normalised_vs_denormalised: singer page missing"))
			}
			r.out.NameLookups++
			seen, seenName = append(seen, s), append(seenName, string(raw))
			at = len(seen) - 1
		}
		names[j] = seenName[at]
	}
	return names, nil
}

// expected is the name a page must show for the singer right now.
func (r *register) expected(s int) string {
	if r.renamed && s == r.cfg.Work.Renamed {
		return newName(s)
	}
	return oldName(s)
}

// rename writes the singer's new name. With the copy it also rewrites every entry that holds the old one.
func (r *register) rename() error {
	s := r.cfg.Work.Renamed
	if r.first(2) {
		r.mark.Mark("client", "renamed")
	}
	reads, writes := r.disk.reads, r.disk.writes
	if err := r.disk.Write(singerBase+int64(s), []byte(newName(s))); err != nil {
		return err
	}
	if r.cfg.Copy {
		if err := r.rewriteCopies(s); err != nil {
			return err
		}
	}
	if err := r.disk.Sync(); err != nil {
		return err
	}
	r.renamed = true
	r.out.RenameReads, r.out.RenameWrites = r.disk.reads-reads, r.disk.writes-writes
	return nil
}

func (r *register) rewriteCopies(s int) error {
	raw, ok, err := r.disk.Read(indexBase + int64(s))
	if err != nil || !ok {
		return errors.Join(err, errors.New("normalised_vs_denormalised: index page missing"))
	}
	for _, id := range strings.Split(string(raw), ",") {
		n, err := strconv.Atoi(id)
		if err != nil {
			return err
		}
		if err := r.rewriteEntry(int64(n), s); err != nil {
			return err
		}
	}
	return nil
}

// rewriteEntry reads an entry, swaps the name in it and writes it back, so the rest of the entry survives.
func (r *register) rewriteEntry(id int64, s int) error {
	if r.first(3) {
		r.mark.Mark("register", "copies_rewritten")
	}
	raw, ok, err := r.disk.Read(entryBase + id)
	if err != nil || !ok {
		return errors.Join(err, errors.New("normalised_vs_denormalised: entry missing"))
	}
	owner, _, good := parseEntry(raw)
	if !good || owner != s {
		return errors.New("normalised_vs_denormalised: the index names an entry of another singer")
	}
	r.out.Copies++
	return r.disk.Write(entryBase+id, entryText(s, newName(s)))
}
