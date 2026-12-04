package main

// board stores the three records. Its handler holds only the next free log page in memory.
type board struct {
	net  Net
	mark Marker
	disk Disk
	snap Durable
	cfg  Config
	out  *Outcome
	next int64 // next free log page; only meaningful with WAL
}

func (b *board) Receive(_ string, msg any) {
	m, ok := msg.(setScene)
	if !ok {
		return
	}
	// A disk error means the node crashed: the update stops where it was and nothing more is sent.
	if b.cfg.WAL {
		_ = b.setWithLog(m.N)
	} else {
		_ = b.setInPlace(m.N)
	}
}

// writeRecord writes scene to record rec's own page.
func (b *board) writeRecord(rec int, scene int64) error {
	return b.disk.Write(int64(rec), []byte(itoa(scene)))
}

// setInPlace writes each record to its page and syncs it before the next, then acknowledges.
func (b *board) setInPlace(scene int64) error {
	b.mark.Mark(boardNode, "apply")
	for rec := 1; rec <= recordCount; rec++ {
		if err := b.writeRecord(rec, scene); err != nil {
			return err
		}
		if err := b.disk.Sync(); err != nil {
			return err
		}
	}
	b.net.Send(boardNode, deskNode, sceneAck{N: scene})
	return nil
}

// setWithLog logs the three records and syncs, writes one commit record and syncs, acknowledges, and only
// then writes the pages, which it does not sync: the log can redo them.
func (b *board) setWithLog(scene int64) error {
	b.mark.Mark(boardNode, "log")
	for rec := 1; rec <= recordCount; rec++ {
		if err := b.disk.Write(b.next+int64(rec-1), encodeUpdate(scene, rec, scene)); err != nil {
			return err
		}
	}
	if err := b.disk.Sync(); err != nil {
		return err
	}
	b.mark.Mark(boardNode, "commit")
	if err := b.disk.Write(b.next+recordCount, encodeCommit(scene)); err != nil {
		return err
	}
	if err := b.disk.Sync(); err != nil {
		return err
	}
	b.next += recordCount + 1
	b.net.Send(boardNode, deskNode, sceneAck{N: scene})
	b.mark.Mark(boardNode, "apply")
	for rec := 1; rec <= recordCount; rec++ {
		if err := b.writeRecord(rec, scene); err != nil {
			return err
		}
	}
	return nil
}

// Restart runs recovery after a crash: with a log it redoes every committed update and drops the rest,
// then looks at what the disk holds. A crash during recovery ends this attempt; the next restart tries again.
func (b *board) Restart() {
	redone, dropped := 0, 0
	if b.cfg.WAL {
		p, err := scan(b.disk.Read)
		if err != nil {
			return
		}
		for _, u := range p.redo {
			for rec := 1; rec <= recordCount; rec++ {
				if err := b.writeRecord(rec, u.values[rec-1]); err != nil {
					return
				}
			}
		}
		if len(p.redo) > 0 {
			if err := b.disk.Sync(); err != nil {
				return
			}
		}
		b.next, redone, dropped = p.next, len(p.redo), p.dropped
		b.mark.Mark(boardNode, "recovered")
	}
	state, _ := look(b.snap.Durable(), false)
	b.out.Checks = append(b.out.Checks, Check{Restart: true, State: state, MaxAcked: b.out.maxAcked(), Redone: redone, Dropped: dropped})
}

// closingLook records what a restart now would find: the durable pages, and with a log the committed
// updates applied on top.
func (b *board) closingLook() {
	state, p := look(b.snap.Durable(), b.cfg.WAL)
	b.out.Audited = true
	b.out.Checks = append(b.out.Checks, Check{State: state, MaxAcked: b.out.maxAcked(), Redone: len(p.redo), Dropped: p.dropped})
}
