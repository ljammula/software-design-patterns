package main

import (
	"strconv"
	"strings"
)

// Page layout: the three records live on pages 1 to 3; the log starts at logBase and grows one page per record.
const (
	recordCount = 3
	logBase     = 100
)

// A log record is one page of text: "U,txn,record,value" for an update and "C,txn" for a commit.
type logRecord struct {
	commit bool
	txn    int64
	rec    int // 1 to recordCount
	value  int64
}

func encodeUpdate(txn int64, rec int, value int64) []byte {
	return []byte("U," + itoa(txn) + "," + strconv.Itoa(rec) + "," + itoa(value))
}

func encodeCommit(txn int64) []byte { return []byte("C," + itoa(txn)) }

// decode reads one log page; ok is false for a page that is not a log record.
func decode(data []byte) (logRecord, bool) {
	parts := strings.Split(string(data), ",")
	switch {
	case len(parts) == 2 && parts[0] == "C":
		txn, err := strconv.ParseInt(parts[1], 10, 64)
		return logRecord{commit: true, txn: txn}, err == nil
	case len(parts) == 4 && parts[0] == "U":
		txn, e1 := strconv.ParseInt(parts[1], 10, 64)
		rec, e2 := strconv.Atoi(parts[2])
		value, e3 := strconv.ParseInt(parts[3], 10, 64)
		return logRecord{txn: txn, rec: rec, value: value}, e1 == nil && e2 == nil && e3 == nil && rec >= 1 && rec <= recordCount
	}
	return logRecord{}, false
}

// update is one logged change to all three records and whether its commit record was seen.
type update struct {
	txn       int64
	values    [recordCount]int64
	have      [recordCount]bool
	committed bool
}

func (u *update) complete() bool { return u.have[0] && u.have[1] && u.have[2] }

// plan is what recovery found in the log: the updates to redo, in commit order, how many it drops, and the
// first free log page.
type plan struct {
	redo    []*update
	dropped int
	next    int64
}

// pageReader reads one page: its bytes, whether it was ever written, and an error if the disk crashed.
type pageReader func(page int64) ([]byte, bool, error)

// scan reads the log from its first page up to the first page that is missing or unreadable.
func scan(read pageReader) (plan, error) {
	var seen []*update
	var p plan
	page := int64(logBase)
	for ; ; page++ {
		data, ok, err := read(page)
		if err != nil {
			return plan{}, err
		}
		rec, valid := decode(data)
		if !ok || !valid {
			break
		}
		seen = takeRecord(seen, rec, &p)
	}
	for _, u := range seen {
		if !u.committed || !u.complete() {
			p.dropped++
		}
	}
	p.next = page
	return p, nil
}

// takeRecord adds one record to the updates seen so far; a commit of a complete update joins the redo list.
func takeRecord(seen []*update, rec logRecord, p *plan) []*update {
	var u *update
	for _, s := range seen {
		if s.txn == rec.txn {
			u = s
		}
	}
	if u == nil {
		u = &update{txn: rec.txn}
		seen = append(seen, u)
	}
	if rec.commit {
		u.committed = true
		if u.complete() {
			p.redo = append(p.redo, u)
		}
		return seen
	}
	u.values[rec.rec-1], u.have[rec.rec-1] = rec.value, true
	return seen
}

// readPage parses a data page; a page never written holds scene 0.
func readPage(data []byte) int64 {
	v, err := strconv.ParseInt(string(data), 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// look is the three records as a restart would find them: the durable pages, and with recovery the
// committed updates of the log applied on top. It also returns what the log scan found.
func look(pages map[int64][]byte, recover bool) ([recordCount]int64, plan) {
	var state [recordCount]int64
	for i := range state {
		state[i] = readPage(pages[int64(i+1)])
	}
	if !recover {
		return state, plan{}
	}
	p, _ := scan(func(page int64) ([]byte, bool, error) {
		data, ok := pages[page]
		return data, ok, nil
	})
	for _, u := range p.redo {
		state = u.values
	}
	return state, p
}
