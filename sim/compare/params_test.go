package compare

import (
	"slices"
	"strings"
	"testing"
)

// paramSpec is a cost spec with two metrics (both lower is better) and cases that carry parameter k = 1, 2, 3, twice each.
func paramSpec() Spec {
	var cases []Case
	for i := 0; i < 6; i++ {
		cases = append(cases, Case{ID: "c" + string(rune('A'+i)), Seed: uint64(i), Params: []Param{{Name: "k", Value: int64(i/2 + 1)}}})
	}
	return Spec{
		Kind: KindCost, Without: "a", With: "b", Distribution: "d",
		Metrics: []Metric{{Name: "time", Unit: "ms", Better: "lower"}, {Name: "calls", Unit: "calls", Better: "lower"}},
		Cases:   cases,
		Params:  []ParamSweep{{Name: "k", ClaimMetric: "time"}},
		Claim:   func(a, b []Arm) (bool, string) { return true, "ok" },
		Run: func(c Case, with bool) Arm {
			k := c.Params[0].Value
			time, calls := 100*k, k
			if with {
				time, calls = 50*k, k+1 // faster, more calls
				if k == 1 {
					time = 150 // slower than without when k is 1
				}
			}
			return okArm(time, calls)
		},
	}
}

func TestParamRowsGiveMediansPerValueAndMarkWhereTheWithArmLoses(t *testing.T) {
	r, err := Results(paramSpec())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Params) != 1 || r.Params[0].Name != "k" || r.Params[0].ClaimMetric != "time" {
		t.Fatalf("params: %+v", r.Params)
	}
	rows := r.Params[0].Rows
	want := []ParamRow{
		{1, []int64{100, 1}, []int64{150, 2}, true, false},
		{2, []int64{200, 2}, []int64{100, 3}, false, false},
		{3, []int64{300, 3}, []int64{150, 4}, false, false},
	}
	if len(rows) != 3 {
		t.Fatalf("rows: %+v", rows)
	}
	for i, w := range want {
		if rows[i].Value != w.Value || !slices.Equal(rows[i].Without, w.Without) || !slices.Equal(rows[i].With, w.With) || rows[i].Loses != w.Loses {
			t.Errorf("row %d: got %+v, want %+v", i, rows[i], w)
		}
	}
}

func TestWithoutAClaimMetricAnyWorseMetricMeansLoses(t *testing.T) {
	s := paramSpec()
	s.Params = []ParamSweep{{Name: "k"}}
	r, err := Results(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range r.Params[0].Rows {
		if !row.Loses { // the with arm makes more calls at every k
			t.Errorf("k=%d: more calls than without, but not marked as losing", row.Value)
		}
	}
	if r.Params[0].ClaimMetric != "" {
		t.Fatal("claim metric should be empty")
	}
}

func TestHigherIsBetterFlipsTheComparison(t *testing.T) {
	if !worse([]Metric{{Name: "m", Better: "higher"}}, "", []int64{10}, []int64{9}) {
		t.Fatal("a lower value is worse when higher is better")
	}
	if worse([]Metric{{Name: "m", Better: "higher"}}, "", []int64{10}, []int64{10}) {
		t.Fatal("a tie is not a loss")
	}
}

func TestParamsAreOptionalAndAppearInJSONAfterTheClaim(t *testing.T) {
	s := paramSpec()
	s.Params = nil
	r, _ := Results(s)
	b, _ := r.JSON()
	if strings.Contains(string(b), `"params"`) {
		t.Fatal("params present although none were asked for")
	}
	r, _ = Results(paramSpec())
	b, _ = r.JSON()
	text := string(b)
	if strings.Index(text, `"claim"`) > strings.Index(text, `"params"`) || !strings.Contains(text, `"claim_metric": "time"`) {
		t.Fatalf("json: %s", text)
	}
}

func TestValidateRejectsEachBadParamSweep(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Spec)
		want string
	}{
		{"empty name", func(s *Spec) { s.Params[0].Name = "" }, "empty or repeated"},
		{"repeated name", func(s *Spec) { s.Params = append(s.Params, s.Params[0]) }, "empty or repeated"},
		{"unknown claim metric", func(s *Spec) { s.Params[0].ClaimMetric = "nope" }, "unknown claim metric"},
		{"case lacks the parameter", func(s *Spec) { s.Cases[2].Params = nil }, "lacks swept parameter"},
		{"fewer than three values", func(s *Spec) {
			for i := range s.Cases {
				s.Cases[i].Params[0].Value = int64(i % 2)
			}
		}, "needs at least 3"},
	}
	for _, tc := range cases {
		s := paramSpec()
		tc.edit(&s)
		if err := Validate(s); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want an error with %q", tc.name, err, tc.want)
		}
	}
}

func TestParamsRejectedOnASafetySpec(t *testing.T) {
	s := goodSpec()
	s.Cases[0].Params = []Param{{Name: "k", Value: 1}}
	s.Params = []ParamSweep{{Name: "k"}}
	if err := Validate(s); err == nil || !strings.Contains(err.Error(), "cost comparison only") {
		t.Fatalf("got %v", err)
	}
}

func TestParamRowWithNoCountedCasesIsAbsentAndNotEvaluated(t *testing.T) {
	s := paramSpec()
	inner := s.Run
	s.Run = func(c Case, with bool) Arm {
		if with && c.Params[0].Value == 1 {
			return Arm{Err: "event cap reached"} // every with-arm case at k=1 errors
		}
		return inner(c, with)
	}
	r, err := Results(s)
	if err != nil {
		t.Fatal(err)
	}
	rows := r.Params[0].Rows
	if !rows[0].Absent || rows[0].Loses {
		t.Fatalf("k=1 has no counted with-arm case: %+v", rows[0])
	}
	if rows[1].Absent || rows[2].Absent {
		t.Fatal("other rows were marked absent")
	}
	b, _ := r.JSON()
	if strings.Count(string(b), `"absent": true`) != 1 {
		t.Fatalf("absent should appear once in the JSON: %s", b)
	}
}

func TestCaseParamReadsByName(t *testing.T) {
	c := Case{Params: []Param{{Name: "a", Value: 3}}}
	if v, ok := c.Param("a"); !ok || v != 3 {
		t.Fatalf("got %d %v", v, ok)
	}
	if _, ok := c.Param("b"); ok {
		t.Fatal("found a parameter the case does not carry")
	}
}
