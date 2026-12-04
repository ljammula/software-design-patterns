package main

import (
	"slices"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

type fakeDisk struct{ pages map[int64][]byte }

func newFakeDisk() *fakeDisk { return &fakeDisk{pages: map[int64][]byte{}} }

func (d *fakeDisk) Write(page int64, data []byte) error {
	d.pages[page] = append([]byte(nil), data...)
	return nil
}

func (d *fakeDisk) Read(page int64) ([]byte, bool, error) {
	data, ok := d.pages[page]
	return data, ok, nil
}

func (d *fakeDisk) Sync() error { return nil }

type fakeMarker struct{ tags []string }

func (m *fakeMarker) Mark(node, tag string) { m.tags = append(m.tags, node+":"+tag) }

var card = Card{ID: 7, Name: "Ada Quill", Postcode: "BS6 7XY", Phone: "555 0142"}

func TestPositionalOldReaderTakesThePhoneForThePostcode(t *testing.T) {
	raw := (positional{}).Encode(releaseNew, card)
	got, err := (positional{}).Decode(releaseOld, raw)
	if err != nil || got.Postcode != "555 0142" || got.Name != "Ada Quill" {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestPositionalNewReaderRunsOffTheEndOfAnOldCard(t *testing.T) {
	raw := (positional{}).Encode(releaseOld, card)
	if _, err := (positional{}).Decode(releaseNew, raw); err == nil {
		t.Fatal("a release 2 reader decoded a release 1 card with no error")
	}
}

func TestPositionalMatchingReleasesRoundTrip(t *testing.T) {
	for _, rel := range []int{releaseOld, releaseNew} {
		want := card
		if rel == releaseOld {
			want.Phone = ""
		}
		got, err := (positional{}).Decode(rel, (positional{}).Encode(rel, card))
		if err != nil || got.Name != want.Name || got.Postcode != want.Postcode || got.Phone != want.Phone || got.ID != want.ID {
			t.Errorf("release %d: %+v, %v", rel, got, err)
		}
	}
}

func TestTaggedOldReaderKeepsTheNewFieldAndWritesItBack(t *testing.T) {
	raw := (tagged{}).Encode(releaseNew, card)
	old, err := (tagged{}).Decode(releaseOld, raw)
	if err != nil || old.Postcode != "BS6 7XY" || old.Phone != "" || len(old.Unknown) != 1 || old.Unknown[0].Tag != tagPhone {
		t.Fatalf("%+v, %v", old, err)
	}
	old.Postcode = "M14 5QD"
	back, err := (tagged{}).Decode(releaseNew, (tagged{}).Encode(releaseOld, old))
	if err != nil || back.Phone != "555 0142" || back.Postcode != "M14 5QD" {
		t.Fatalf("%+v, %v", back, err)
	}
}

func TestTaggedNewReaderUsesTheDefaultForAMissingField(t *testing.T) {
	got, err := (tagged{}).Decode(releaseNew, (tagged{}).Encode(releaseOld, card))
	if err != nil || got.Phone != "" || got.Name != "Ada Quill" || len(got.Unknown) != 0 {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestTaggedRejectsATruncatedField(t *testing.T) {
	raw := (tagged{}).Encode(releaseNew, card)
	if _, err := (tagged{}).Decode(releaseNew, raw[:len(raw)-1]); err == nil {
		t.Fatal("a truncated record decoded")
	}
	if _, err := (tagged{}).Decode(releaseNew, raw[:1]); err == nil {
		t.Fatal("a lone tag decoded")
	}
}

func steps(ss ...Step) []Step {
	for i := range ss {
		ss[i].Card = card
	}
	return ss
}

func run(t *testing.T, tagged bool, latest int, ss []Step) Outcome {
	t.Helper()
	out, err := Run(newFakeDisk(), &fakeMarker{}, Config{Tagged: tagged, Latest: latest, Steps: steps(ss...)})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMatchingReleasesPassBothCodecs(t *testing.T) {
	for _, tg := range []bool{false, true} {
		for _, rel := range []int{releaseOld, releaseNew} {
			out := run(t, tg, rel, []Step{{Writer: rel, Reader: rel, Updater: rel}})
			if !Correct(out) || out.Done != 1 || out.Checked == 0 {
				t.Errorf("tagged=%v release=%d: %+v", tg, rel, out)
			}
		}
	}
}

func TestOldReaderOfANewCardIsWrongPositionallyAndRightTagged(t *testing.T) {
	s := []Step{{Writer: releaseNew, Reader: releaseOld}}
	if out := run(t, false, releaseNew, s); out.Wrong != 1 || Correct(out) {
		t.Fatalf("positional: %+v", out)
	}
	if out := run(t, true, releaseNew, s); !Correct(out) {
		t.Fatalf("tagged: %+v", out)
	}
}

func TestNewReaderOfAnOldCardFailsPositionallyAndTakesTheDefaultTagged(t *testing.T) {
	s := []Step{{Writer: releaseOld, Reader: releaseNew}}
	if out := run(t, false, releaseNew, s); out.Errors != 1 || out.Done != 0 {
		t.Fatalf("positional: %+v", out)
	}
	if out := run(t, true, releaseNew, s); !Correct(out) {
		t.Fatalf("tagged: %+v", out)
	}
}

func TestRewriteByOldCodeKeepsThePhoneOnlyWhenTagged(t *testing.T) {
	s := []Step{{Writer: releaseNew, Reader: releaseNew, Updater: releaseOld}}
	if out := run(t, false, releaseNew, s); Correct(out) {
		t.Fatalf("positional rewrite passed: %+v", out)
	}
	if out := run(t, true, releaseNew, s); !Correct(out) || out.Done != 1 {
		t.Fatalf("tagged rewrite: %+v", out)
	}
}

// forgetful is the tagged codec without kept fields: it drops what it does not know.
type forgetful struct{ tagged }

func (f forgetful) Decode(release int, raw []byte) (Card, error) {
	c, err := f.tagged.Decode(release, raw)
	c.Unknown = nil
	return c, err
}

func TestADroppedFieldShowsAsAWrongValue(t *testing.T) {
	r := &runner{disk: newFakeDisk(), mark: &fakeMarker{}, codec: forgetful{}, cfg: Config{Latest: releaseNew}}
	s := steps(Step{Writer: releaseNew, Reader: releaseNew, Updater: releaseOld})[0]
	if err := r.card(0, s); err != nil {
		t.Fatal(err)
	}
	if r.out.Wrong != 1 || r.out.Problems[0].Field != "phone" || Correct(r.out) {
		t.Fatalf("%+v", r.out)
	}
}

func TestProblemsNameTheCardAndTheField(t *testing.T) {
	out := run(t, false, releaseNew, []Step{{Writer: releaseNew, Reader: releaseNew}, {Writer: releaseNew, Reader: releaseOld}})
	if len(out.Problems) != 1 || out.Problems[0].Card != 1 || out.Problems[0].Field != "postcode" || out.Problems[0].Release != releaseOld {
		t.Fatalf("%+v", out.Problems)
	}
}

func TestMarksFollowTheFlow(t *testing.T) {
	m := &fakeMarker{}
	cfg := Config{Tagged: true, Latest: releaseNew, Steps: steps(Step{Writer: releaseNew, Reader: releaseOld, Updater: releaseOld})}
	if _, err := Run(newFakeDisk(), m, cfg); err != nil {
		t.Fatal(err)
	}
	want := []string{"writer:card_written", "reader:card_read", "updater:card_updated", "reader:card_checked"}
	if !slices.Equal(m.tags, want) {
		t.Fatalf("tags %v", m.tags)
	}
}

func TestConfigIsValidated(t *testing.T) {
	bad := []Config{
		{Latest: 2},
		{Latest: 0, Steps: steps(Step{Writer: 1, Reader: 1})},
		{Latest: 2, Steps: steps(Step{Writer: 3, Reader: 1})},
		{Latest: 2, Steps: steps(Step{Writer: 1, Reader: 0})},
		{Latest: 2, Steps: steps(Step{Writer: 1, Reader: 1, Updater: 3})},
	}
	for i, c := range bad {
		if _, err := Run(newFakeDisk(), &fakeMarker{}, c); err == nil {
			t.Errorf("config %d was accepted", i)
		}
	}
}

func TestSimulatedWorldExamplePassesTaggedAndFailsPositional(t *testing.T) {
	run := func(tg bool) Outcome {
		w := sim.NewWorld(exampleSeed, sim.Options{})
		out, err := Run(w.Disk("store"), w.Log, Config{Tagged: tg, Latest: releaseNew, Steps: exampleSteps(DrawCards(w.Stream("workload"), 4))})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := run(true); !Correct(out) || out.Done != 4 {
		t.Fatalf("tagged: %+v", out)
	}
	if out := run(false); Correct(out) || out.Errors != 2 || out.Wrong != 1 {
		t.Fatalf("positional: %+v", out)
	}
}
