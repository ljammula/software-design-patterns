package compare

import (
	"slices"
	"strings"
	"testing"
)

func okArm(vals ...int64) Arm { return Arm{Correct: true, Acked: 1, Attempted: 2, Values: vals} }

func safetyCases(n, noFault int) []Case {
	cs := make([]Case, n)
	for i := range cs {
		cs[i] = Case{ID: "c" + string(rune('A'+i)), Seed: uint64(i), Fault: i >= noFault}
	}
	return cs
}

func goodSpec() Spec {
	return Spec{
		Kind: KindSafety, Without: "a", With: "b", Distribution: "d",
		Metrics: []Metric{{Name: "m", Unit: "u", Better: "lower"}},
		Cases:   safetyCases(20, 2),
		Run:     func(Case, bool) Arm { return okArm(1) },
	}
}

func TestValidateRejectsEachBadSpec(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Spec)
		want string
	}{
		{"unknown kind", func(s *Spec) { s.Kind = "x" }, "unknown kind"},
		{"too few safety cases", func(s *Spec) { s.Cases = safetyCases(19, 2) }, "at least 20"},
		{"no no-fault case", func(s *Spec) { s.Cases = safetyCases(20, 0) }, "no-fault"},
		{"duplicate ids", func(s *Spec) { s.Cases[1].ID = s.Cases[0].ID }, "duplicate"},
		{"cost without claim", func(s *Spec) { s.Kind = KindCost }, "needs Claim"},
		{"safety with claim", func(s *Spec) { s.Claim = func(a, b []Arm) (bool, string) { return true, "" } }, "must not set Claim"},
		{"bad better", func(s *Spec) { s.Metrics[0].Better = "up" }, "Better"},
		{"no metrics", func(s *Spec) { s.Metrics = nil }, "metrics"},
		{"no run", func(s *Spec) { s.Run = nil }, "Run"},
		{"no fault case", func(s *Spec) { s.Cases = safetyCases(20, 20) }, "fault case"},
		{"too many cases", func(s *Spec) { s.Cases = safetyCases(61, 2) }, "at most 60"},
		{"empty metric name", func(s *Spec) { s.Metrics[0].Name = "" }, "metric name"},
		{"duplicate metric name", func(s *Spec) { s.Metrics = append(s.Metrics, s.Metrics[0]) }, "duplicate metric"},
		{"empty without", func(s *Spec) { s.Without = "" }, "Without"},
		{"empty with", func(s *Spec) { s.With = "" }, "With"},
		{"empty distribution", func(s *Spec) { s.Distribution = "" }, "Distribution"},
		{"empty case id", func(s *Spec) { s.Cases[3].ID = "" }, "case id"},
		{"cost without cases", func(s *Spec) {
			s.Kind, s.Cases = KindCost, nil
			s.Claim = func(a, b []Arm) (bool, string) { return true, "" }
		}, "at least one case"},
	}
	for _, tc := range cases {
		s := goodSpec()
		tc.edit(&s)
		err := Validate(s)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want error containing %q", tc.name, err, tc.want)
		}
	}
	if err := Validate(goodSpec()); err != nil {
		t.Errorf("good spec rejected: %v", err)
	}
}

func TestResultsRejectsValuesLengthMismatch(t *testing.T) {
	s := goodSpec()
	s.Run = func(Case, bool) Arm { return okArm(1, 2) }
	if _, err := Results(s); err == nil || !strings.Contains(err.Error(), "values") {
		t.Fatalf("got %v", err)
	}
}

func TestResultsSummarisesGroupsAndMedians(t *testing.T) {
	s := goodSpec()
	s.Cases = safetyCases(20, 2)
	idx := map[string]int64{}
	for i, c := range s.Cases {
		idx[c.ID] = int64(i)
	}
	s.Run = func(c Case, with bool) Arm {
		a := okArm(idx[c.ID])
		a.Correct = with
		if idx[c.ID] == 5 {
			a.Err = "boom"
		}
		return a
	}
	r, err := Results(s)
	if err != nil {
		t.Fatal(err)
	}
	w, wo := r.Arms.With.All, r.Arms.Without.All
	if w.Cases != 20 || w.Correct != 19 || w.Errors != 1 || wo.Correct != 0 {
		t.Errorf("with %+v without %+v", w, wo)
	}
	if got := r.Arms.With.NoFault; got.Cases != 2 || got.Metrics[0].Max != 1 {
		t.Errorf("no-fault %+v", got)
	}
	if got := w.Metrics[0]; got.Min != 0 || got.Median != 10 || got.Max != 19 || got.N != 19 { // lower median of 0..19 without 5
		t.Errorf("range %+v", got)
	}
	if r.Claim != nil {
		t.Error("safety report has a claim")
	}
}

func TestCostClaimIsReported(t *testing.T) {
	s := goodSpec()
	s.Kind = KindCost
	s.Claim = func(a, b []Arm) (bool, string) { return len(a) == len(b), " same length " }
	r, err := Results(s)
	if err != nil || r.Claim == nil || !r.Claim.OK || r.Claim.Statement != "same length" {
		t.Fatalf("%+v %v", r.Claim, err)
	}
}

func TestJSONIsStableAndEndsWithNewline(t *testing.T) {
	r, err := Results(goodSpec())
	if err != nil {
		t.Fatal(err)
	}
	a, _ := r.JSON()
	b, _ := r.JSON()
	if string(a) != string(b) || !strings.HasSuffix(string(a), "}\n") || !strings.HasPrefix(string(a), "{\n  \"kind\": \"safety\"") {
		t.Fatalf("unstable or malformed:\n%s", a)
	}
}

func TestResultsRejectsTooManyEvents(t *testing.T) {
	s := goodSpec()
	s.Run = func(c Case, with bool) Arm {
		a := okArm(1)
		a.Events = maxEvents + 1
		return a
	}
	if _, err := Results(s); err == nil || !strings.Contains(err.Error(), "events") {
		t.Fatalf("got %v", err)
	}
	s.Run = func(Case, bool) Arm { a := okArm(1); a.Events = maxEvents; return a }
	if _, err := Results(s); err != nil {
		t.Fatalf("at the cap: %v", err)
	}
}

func TestErroredArmContributesNoValuesAndNoProgress(t *testing.T) {
	s := goodSpec()
	s.Run = func(c Case, with bool) Arm {
		a := okArm(7)
		if c.ID == "cA" {
			a = Arm{Err: "boom", Acked: 2, Attempted: 2, Values: []int64{999}}
		}
		return a
	}
	r, err := Results(s)
	if err != nil {
		t.Fatal(err)
	}
	all := r.Arms.With.All
	if all.Errors != 1 || all.Acked != 19 || all.Attempted != 38 || all.Metrics[0].Max != 7 || all.Metrics[0].N != 19 {
		t.Fatalf("%+v", all)
	}
}

func TestAbsentValuesAreLeftOutOfTheSpread(t *testing.T) {
	s := goodSpec()
	s.Run = func(c Case, with bool) Arm {
		a := okArm(5)
		if c.ID == "cB" {
			a.Values, a.Absent = []int64{0}, []bool{true}
		}
		return a
	}
	r, err := Results(s)
	if err != nil {
		t.Fatal(err)
	}
	if m := r.Arms.With.All.Metrics[0]; m.N != 19 || m.Min != 5 {
		t.Fatalf("%+v", m)
	}
	s.Run = func(Case, bool) Arm { a := okArm(5); a.Absent = []bool{true, true}; return a }
	if _, err := Results(s); err == nil {
		t.Fatal("Absent of the wrong length accepted")
	}
}

func TestErroredArmWithBadValuesIsCountedNotRejected(t *testing.T) {
	s := goodSpec()
	s.Run = func(c Case, with bool) Arm {
		if c.ID == "cC" {
			return Arm{Err: "boom"}
		}
		return okArm(1)
	}
	r, err := Results(s)
	if err != nil || r.Arms.With.All.Errors != 1 || r.Arms.Without.All.Errors != 1 {
		t.Fatalf("%v %+v", err, r.Arms.With.All)
	}
}

func TestEmptySpreadOmitsMinMedianMax(t *testing.T) {
	s := goodSpec()
	s.Run = func(Case, bool) Arm { a := okArm(1); a.Absent = []bool{true}; return a }
	r, err := Results(s)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := r.JSON()
	text := string(b)
	if !strings.Contains(text, `"n": 0`) || strings.Contains(text, `"min"`) || strings.Contains(text, `"median"`) {
		t.Fatalf("empty spread rendered with a range:\n%s", text)
	}
	s.Run = func(Case, bool) Arm { return okArm(1) }
	r, _ = Results(s)
	b, _ = r.JSON()
	if !strings.Contains(string(b), `"min": 1`) {
		t.Fatal("a spread with values lost its range")
	}
}

func sweepSpec() Spec {
	s := goodSpec()
	s.Sweep = &Sweep{
		Total:  7,
		Params: []SweepParam{{Name: "a", Values: []int64{1, 2}}, {Name: "b", Values: []int64{10, 20, 30}}},
		Run: func(v []int64, c Case) Arm {
			a := okArm(1)
			a.Correct = v[0]*100+v[1] != 120 // one combination fails everywhere
			a.Acked = a.Attempted
			if v[1] == 30 {
				a.Acked = 0 // never completes
			}
			return a
		},
	}
	return s
}

func TestSweepRowsFollowParameterOrderOverFaultCases(t *testing.T) {
	r, err := Results(sweepSpec())
	if err != nil {
		t.Fatal(err)
	}
	want := [][]int64{{1, 10}, {1, 20}, {1, 30}, {2, 10}, {2, 20}, {2, 30}}
	if r.Sweep == nil || len(r.Sweep.Rows) != len(want) {
		t.Fatalf("sweep %+v", r.Sweep)
	}
	for i, row := range r.Sweep.Rows {
		if !slices.Equal(row.Values, want[i]) || row.Cases != 18 { // 20 cases, 2 without a fault
			t.Errorf("row %d: %+v", i, row)
		}
	}
	if row := r.Sweep.Rows[1]; row.Correct != 0 || row.Completed != 18 {
		t.Errorf("failing row %+v", row)
	}
	if r.Sweep.Total != 7 {
		t.Errorf("total %d", r.Sweep.Total)
	}
	if row := r.Sweep.Rows[2]; row.Correct != 18 || row.Completed != 0 {
		t.Errorf("never-completing row %+v", row)
	}
}

func TestSweepIsOptionalAndAppearsInJSON(t *testing.T) {
	r, err := Results(goodSpec())
	if err != nil || r.Sweep != nil {
		t.Fatalf("%v %+v", err, r.Sweep)
	}
	b, _ := r.JSON()
	if strings.Contains(string(b), "sweep") {
		t.Fatal("a spec without a sweep wrote one")
	}
	r, _ = Results(sweepSpec())
	b, _ = r.JSON()
	if !strings.Contains(string(b), `"sweep"`) || !strings.Contains(string(b), `"completed"`) {
		t.Fatalf("sweep missing:\n%s", b)
	}
}

func TestValidateRejectsEachBadSweep(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Spec)
		want string
	}{
		{"no params", func(s *Spec) { s.Sweep.Params = nil }, "at least one parameter"},
		{"one value", func(s *Spec) { s.Sweep.Params[0].Values = []int64{1} }, "at least 2 values"},
		{"too many rows", func(s *Spec) {
			s.Sweep.Params = []SweepParam{{"a", []int64{1, 2, 3, 4, 5}}, {"b", []int64{1, 2, 3, 4}}}
		}, "at most 16 rows"},
		{"no run", func(s *Spec) { s.Sweep.Run = nil }, "Sweep.Run"},
		{"empty name", func(s *Spec) { s.Sweep.Params[1].Name = "" }, "name is empty"},
		{"no fault case", func(s *Spec) { s.Cases = safetyCases(20, 20) }, "fault case"},
		{"negative total", func(s *Spec) { s.Sweep.Total = -1 }, "Total"},
		{"repeated value", func(s *Spec) { s.Sweep.Params[1].Values = []int64{10, 20, 10} }, "repeats a value"},
	}
	for _, tc := range cases {
		s := sweepSpec()
		tc.edit(&s)
		if err := Validate(s); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.name, err, tc.want)
		}
	}
	s := sweepSpec()
	s.Sweep.Params = []SweepParam{{"a", []int64{1, 2, 3, 4}}, {"b", []int64{1, 2, 3, 4}}}
	if err := Validate(s); err != nil {
		t.Errorf("16 rows rejected: %v", err)
	}
}

func TestSweepErrorArmIsNeitherCorrectNorCompleted(t *testing.T) {
	s := sweepSpec()
	s.Sweep.Run = func(v []int64, c Case) Arm { return Arm{Err: "boom", Correct: true, Acked: 2, Attempted: 2} }
	r, err := Results(s)
	if err != nil || r.Sweep.Rows[0].Correct != 0 || r.Sweep.Rows[0].Completed != 0 {
		t.Fatalf("%v %+v", err, r.Sweep)
	}
}
