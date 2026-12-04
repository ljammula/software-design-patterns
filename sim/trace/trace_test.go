package trace

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ljammula/software-design-patterns/sim"
)

func events() []sim.Event {
	return []sim.Event{
		{At: 0, Kind: sim.KindMark, Node: "c", Name: "one"},
		{At: 1, Kind: sim.KindSend, Node: "c", To: "s", Name: "main.req", Data: "x"},
		{At: 2, Kind: sim.KindTimer, Node: "c"},
		{At: 3, Kind: sim.KindMark, Node: "s", Name: "two"},
		{At: 4, Kind: sim.KindResult, Node: "c", Name: "done"},
	}
}

func decode(t *testing.T, b []byte) Trace {
	t.Helper()
	var tr Trace
	if err := json.Unmarshal(b, &tr); err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestBuildKeepsDefaultKindsAndNumbersSteps(t *testing.T) {
	b, err := Build(Meta{Pattern: "p", Scenario: "s"}, events(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	tr := decode(t, b)
	if len(tr.Steps) != 4 || tr.Steps[1].Name != "send main.req" || tr.Steps[1].To != "s" || tr.Steps[3].N != 4 {
		t.Fatalf("steps %+v", tr.Steps)
	}
	if tr.Schema != 1 || tr.Source != "simulated" {
		t.Fatalf("header %+v", tr)
	}
}

func TestStagesRunFromMarkToStepBeforeTheNext(t *testing.T) {
	b, _ := Build(Meta{}, events(), Options{})
	got := decode(t, b).Stages
	want := []Stage{{"one", 1, 2}, {"two", 3, 4}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("stages %+v", got)
	}
}

func TestFilterOverridesKindsButKeepsMarks(t *testing.T) {
	b, _ := Build(Meta{}, events(), Options{Kinds: []string{sim.KindResult}})
	tr := decode(t, b)
	if len(tr.Steps) != 3 || tr.Stages[1].First != 2 || tr.Stages[1].Last != 3 {
		t.Fatalf("%+v %+v", tr.Steps, tr.Stages)
	}
}

func TestLongInputIsCutWithAVisibleSuffix(t *testing.T) {
	ev := []sim.Event{{Kind: sim.KindSend, Node: "a", Data: strings.Repeat("é", 3000)}}
	tr := decode(t, mustBuild(t, ev))
	got := []rune(tr.Steps[0].Input)
	if len(got) != MaxInput || !strings.HasSuffix(tr.Steps[0].Input, "[cut]") {
		t.Fatalf("len %d", len(got))
	}
}

func mustBuild(t *testing.T, ev []sim.Event) []byte {
	t.Helper()
	b, err := Build(Meta{}, ev, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestOverTheStepCapIsAnError(t *testing.T) {
	var ev []sim.Event
	for i := 0; i <= MaxSteps; i++ {
		ev = append(ev, sim.Event{Kind: sim.KindSend, Node: "a"})
	}
	if _, err := Build(Meta{Pattern: "p", Scenario: "s"}, ev, Options{}); err == nil || !strings.Contains(err.Error(), "trace_filter") {
		t.Fatalf("err %v", err)
	}
}

func TestOverTheByteCapIsAnError(t *testing.T) {
	ev := make([]sim.Event, 0, MaxSteps)
	for i := 0; i < MaxSteps; i++ {
		ev = append(ev, sim.Event{Kind: sim.KindSend, Node: "a", Data: strings.Repeat("x", MaxInput)})
	}
	if _, err := Build(Meta{}, ev, Options{}); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Fatalf("err %v", err)
	}
}

// fixtureSHA is pinned in tests/test_traces.py too: Go and Python must hash the same files to it.
const fixtureSHA = "1632e5a89fb8c156ab9d2328d864255de42859ed8d4fa3081746d5d1015fe866"

func TestExampleSHAMatchesThePythonCheck(t *testing.T) {
	got := ExampleSHA([]File{{"a.go", []byte("x")}, {"b.go", []byte("yz")}})
	if got != fixtureSHA {
		t.Fatalf("got %s", got)
	}
}

func TestExampleSHAChangesWithNamesAndSplits(t *testing.T) {
	base := ExampleSHA([]File{{"a.go", []byte("x")}, {"b.go", []byte("yz")}})
	renamed := []File{{"a.go", []byte("x")}, {"c.go", []byte("yz")}}
	moved := []File{{"a.go", []byte("xy")}, {"b.go", []byte("z")}}
	if ExampleSHA(renamed) == base || ExampleSHA(moved) == base {
		t.Error("a rename or a moved split kept the hash")
	}
}

func TestWindowKeepsTheStageInProgressAtStepOne(t *testing.T) {
	b, err := Build(Meta{}, events(), Options{Window: []int64{1, 3}})
	if err != nil {
		t.Fatal(err)
	}
	tr := decode(t, b)
	want := []Stage{{"one", 1, 1}, {"two", 2, 2}}
	if len(tr.Steps) != 2 || tr.Steps[0].Name != "send main.req" || tr.Steps[0].Note != "window start" {
		t.Fatalf("steps %+v", tr.Steps)
	}
	if len(tr.Stages) != 2 || tr.Stages[0] != want[0] || tr.Stages[1] != want[1] {
		t.Fatalf("stages %+v", tr.Stages)
	}
	if len(tr.Window) != 2 || tr.Window[0] != 1 || tr.Window[1] != 3 {
		t.Fatalf("window %v", tr.Window)
	}
}

func TestWindowStartingOnAMarkNeedsNoAnchor(t *testing.T) {
	tr := decode(t, mustBuildOpts(t, events(), Options{Window: []int64{3, 4}}))
	if tr.Steps[0].Note != "" || tr.Stages[0] != (Stage{"two", 1, 2}) {
		t.Fatalf("%+v %+v", tr.Steps, tr.Stages)
	}
}

func TestNoWindowLeavesTheHeaderWithoutOne(t *testing.T) {
	if strings.Contains(string(mustBuild(t, events())), `"window"`) {
		t.Fatal("window field without a window")
	}
}

func TestEveryStageStartsAtItsMarkStepOrTheWindowStart(t *testing.T) {
	for _, opts := range []Options{{}, {Window: []int64{1, 4}}, {Window: []int64{3, 4}}} {
		tr := decode(t, mustBuildOpts(t, events(), opts))
		for i, s := range tr.Stages {
			st := tr.Steps[s.First-1]
			isMark := st.Name == "mark "+s.Tag
			if !isMark && !(i == 0 && s.First == 1 && st.Note == "window start") {
				t.Errorf("%v stage %d %+v starts at %+v", opts.Window, i, s, st)
			}
		}
		if len(tr.Stages) > 0 && tr.Stages[0].First != 1 {
			t.Errorf("%v: stage 0 starts at %d", opts.Window, tr.Stages[0].First)
		}
	}
}

func mustBuildOpts(t *testing.T, ev []sim.Event, o Options) []byte {
	t.Helper()
	b, err := Build(Meta{}, ev, o)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEveryTextFieldIsCut(t *testing.T) {
	long := strings.Repeat("n", 3000)
	ev := []sim.Event{{Kind: sim.KindSend, Node: long, To: long, Name: long, Data: long}}
	st := decode(t, mustBuild(t, ev)).Steps[0]
	for i, v := range []string{st.Lane, st.To, st.Name, st.Input} {
		if len([]rune(v)) != MaxInput || !strings.HasSuffix(v, "[cut]") {
			t.Errorf("field %d has %d characters", i, len([]rune(v)))
		}
	}
}

func TestEmptyKindListIsAnError(t *testing.T) {
	if _, err := Build(Meta{}, events(), Options{Kinds: []string{}}); err == nil || !strings.Contains(err.Error(), "trace_filter") {
		t.Fatalf("err %v", err)
	}
}

func TestBadWindowIsAnError(t *testing.T) {
	for _, w := range [][]int64{{1}, {5, 2}, {1, 2, 3}} {
		if _, err := Build(Meta{}, events(), Options{Window: w}); err == nil {
			t.Errorf("window %v accepted", w)
		}
	}
}

func TestLeadingStepsBelongToTheFirstStage(t *testing.T) {
	ev := append([]sim.Event{{At: 0, Kind: sim.KindFaultStart, Node: "c", To: "s", Name: "delay"}}, events()...)
	tr := decode(t, mustBuild(t, ev))
	if tr.Stages[0] != (Stage{"one", 1, 3}) || tr.Steps[tr.Stages[0].First].Name != "mark one" {
		t.Fatalf("%+v", tr.Stages)
	}
}
