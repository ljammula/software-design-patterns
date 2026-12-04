package main

import (
	"errors"
	"strconv"

	"github.com/ljammula/software-design-patterns/sim"
)

// Disk is the page store the example needs; each card lives on the page of its position.
type Disk interface {
	Write(page int64, data []byte) error
	Read(page int64) ([]byte, bool, error)
	Sync() error
}

// Marker records a stage boundary for diagrams.
type Marker interface {
	Mark(node, tag string)
}

// Step is one card's life during a rolling upgrade: which release writes it, which reads it, and which
// release's code, if any, reads it, changes the postcode and writes it back.
type Step struct {
	Card    Card
	Writer  int
	Reader  int
	Updater int // 0 when nobody changes the card
}

// Config chooses the codec and gives the steps. Latest is the release that audits each updated card.
type Config struct {
	Tagged bool
	Latest int
	Steps  []Step
}

func (c Config) validate() error {
	if len(c.Steps) < 1 {
		return errors.New("schema_evolution: no steps")
	}
	if c.Latest < releaseOld || c.Latest > releaseNew {
		return errors.New("schema_evolution: Latest must be release 1 or 2")
	}
	for _, s := range c.Steps {
		for _, r := range []int{s.Writer, s.Reader} {
			if r < releaseOld || r > releaseNew {
				return errors.New("schema_evolution: a step names a release that does not exist")
			}
		}
		if s.Updater < 0 || s.Updater > releaseNew {
			return errors.New("schema_evolution: a step names an updater release that does not exist")
		}
	}
	return nil
}

// Problem is one thing a check found wrong.
type Problem struct {
	Card    int
	Release int // the release that read the card
	Field   string
	Got     string
	Want    string
	Err     string // set when the card could not be decoded
}

// Outcome is what the checks found.
type Outcome struct {
	Records      int
	Done         int   // cards whose reads all decoded
	Checked      int   // fields compared with the truth
	Wrong        int   // fields that decoded to the wrong value
	Errors       int   // cards a release could not decode
	WrittenBytes int64 // bytes the first write of each card took
	Problems     []Problem
}

// Run writes each card, reads it, optionally updates it, and checks every field a reader knows.
func Run(disk Disk, mark Marker, cfg Config) (Outcome, error) {
	if err := cfg.validate(); err != nil {
		return Outcome{}, err
	}
	var codec Codec = positional{}
	if cfg.Tagged {
		codec = tagged{}
	}
	r := &runner{disk: disk, mark: mark, codec: codec, cfg: cfg}
	for i, s := range cfg.Steps {
		if err := r.card(i, s); err != nil {
			return Outcome{}, err
		}
	}
	r.out.Records = len(cfg.Steps)
	return r.out, nil
}

type runner struct {
	disk  Disk
	mark  Marker
	codec Codec
	cfg   Config
	out   Outcome
}

// card runs one card through its steps. A card that a release cannot decode stops there.
func (r *runner) card(i int, s Step) error {
	raw := r.codec.Encode(s.Writer, withoutUnknown(s.Card))
	r.out.WrittenBytes += int64(len(raw))
	if err := r.store(i, raw); err != nil {
		return err
	}
	r.mark.Mark("writer", "card_written")
	ok, err := r.check(i, s, s.Reader, false)
	if err != nil || !ok {
		return err
	}
	if s.Updater != 0 {
		if ok, err = r.update(i, s); err != nil || !ok {
			return err
		}
		r.mark.Mark("reader", "card_checked")
		if ok, err = r.check(i, s, r.cfg.Latest, true); err != nil || !ok {
			return err
		}
	}
	r.out.Done++
	return nil
}

func withoutUnknown(c Card) Card { c.Unknown = nil; return c }

func (r *runner) store(i int, raw []byte) error {
	if err := r.disk.Write(int64(i), raw); err != nil {
		return err
	}
	return r.disk.Sync()
}

func (r *runner) load(i int) ([]byte, error) {
	raw, ok, err := r.disk.Read(int64(i))
	if err == nil && !ok {
		err = errors.New("schema_evolution: card " + strconv.Itoa(i) + " is missing")
	}
	return raw, err
}

// update has the updater's release read the card, change the postcode and write it back.
func (r *runner) update(i int, s Step) (bool, error) {
	raw, err := r.load(i)
	if err != nil {
		return false, err
	}
	c, derr := r.codec.Decode(s.Updater, raw)
	if derr != nil {
		r.fail(i, s.Updater, derr)
		return false, nil
	}
	c.Postcode = updatedPostcode(s.Card)
	r.mark.Mark("updater", "card_updated")
	return true, r.store(i, r.codec.Encode(s.Updater, c))
}

func updatedPostcode(c Card) string { return "NEW " + c.Postcode }

func (r *runner) fail(i, release int, err error) {
	r.out.Errors++
	r.out.Problems = append(r.out.Problems, Problem{Card: i, Release: release, Err: err.Error()})
}

// check reads the card as the release and compares each field that release knows with the truth.
func (r *runner) check(i int, s Step, release int, updated bool) (bool, error) {
	raw, err := r.load(i)
	if err != nil {
		return false, err
	}
	if !updated {
		r.mark.Mark("reader", "card_read")
	}
	got, derr := r.codec.Decode(release, raw)
	if derr != nil {
		r.fail(i, release, derr)
		return false, nil
	}
	for _, f := range truth(s, release, updated) {
		r.out.Checked++
		if have := f.of(got); have != f.want {
			r.record(i, release, f, have)
		}
	}
	return true, nil
}

type fieldCheck struct {
	name string
	want string
	of   func(Card) string
}

// truth lists the fields the release knows with the value each must have. A field the writer's release
// did not have reads as empty, the default.
func truth(s Step, release int, updated bool) []fieldCheck {
	c := s.Card
	postcode := c.Postcode
	if updated {
		postcode = updatedPostcode(c)
	}
	phone := ""
	if s.Writer >= releaseNew {
		phone = c.Phone
	}
	out := []fieldCheck{
		{"id", strconv.FormatUint(uint64(c.ID), 10), func(x Card) string { return strconv.FormatUint(uint64(x.ID), 10) }},
		{"name", c.Name, func(x Card) string { return x.Name }},
		{"postcode", postcode, func(x Card) string { return x.Postcode }},
	}
	if release >= releaseNew {
		out = append(out, fieldCheck{"phone", phone, func(x Card) string { return x.Phone }})
	}
	return out
}

// record counts a wrong field. A phone number a rewrite dropped shows here as an empty or wrong value.
func (r *runner) record(i, release int, f fieldCheck, have string) {
	r.out.Wrong++
	r.out.Problems = append(r.out.Problems, Problem{Card: i, Release: release, Field: f.name, Got: have, Want: f.want})
}

// Correct is the one invariant: every field a reader knows decodes to its true value, whether the card was
// just written or rewritten by older code. A run with no cards proves nothing, so it fails.
func Correct(o Outcome) bool {
	return o.Records > 0 && o.Wrong == 0 && o.Errors == 0
}

var (
	names    = []string{"Ada Quill", "Bram Marsh", "Cora Ode", "Dev Lund", "Elin Vale", "Finn Ruiz", "Gita Shaw", "Hugo Tran"}
	postcode = []string{"BS6 7XY", "M14 5QD", "EH3 9LP", "CF10 2NB", "LS1 4AT", "G12 8QQ"}
)

// DrawCards makes n cards from the world's workload stream, each with a phone number.
func DrawCards(r *sim.Rand, n int) []Card {
	cards := make([]Card, n)
	for i := range cards {
		cards[i] = Card{
			ID:       uint32(1000 + i),
			Name:     names[r.Pick(len(names))],
			Postcode: postcode[r.Pick(len(postcode))],
			Phone:    "555 " + strconv.FormatInt(1000+r.Between(0, 8999), 10),
		}
	}
	return cards
}
