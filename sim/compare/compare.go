// Package compare runs one pattern against its absence over a list of seeded cases and
// summarises the result as integers only, so the report can be committed and re-checked byte for byte.
package compare

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Kinds of comparison.
const (
	KindSafety = "safety"
	KindCost   = "cost"
)

const (
	minSafetyCases = 20
	maxMetrics     = 4
	maxCases       = 60
	maxEvents      = 200000
	maxSweepRows   = 16
	minSweepValues = 2
)

// Metric names one measured number. Better is "lower" or "higher".
type Metric struct {
	Name   string `json:"name"`
	Unit   string `json:"unit"`
	Better string `json:"better"`
}

// Param is one named integer a case was drawn with.
type Param struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
}

// Case is one seeded run. Fault is true when the case belongs to the fault group.
type Case struct {
	ID     string
	Seed   uint64
	Fault  bool
	Params []Param
}

// Arm is what one arm did in one case. Values line up with the spec's Metrics. An arm with Err
// contributes no values and no progress; only the error count.
type Arm struct {
	Correct   bool
	Acked     int64
	Attempted int64
	Values    []int64
	Absent    []bool // optional, aligned with Values: true leaves that value out of the spread
	Events    int64  // simulated events the case took, at most maxEvents
	Err       string
}

// SweepParam is one swept parameter and the values it takes.
type SweepParam struct {
	Name   string  `json:"name"`
	Values []int64 `json:"values"`
}

// Sweep runs the pattern's own arm at every combination of the swept parameters over the fault cases.
// Run receives one value per parameter, in parameter order. Rows come out with the first parameter
// changing slowest.
type Sweep struct {
	Total  int64 // N: the total the two swept counts are measured against; the page's overlap explanations need it, so set it for a W and R sweep. Not negative.
	Params []SweepParam
	Run    func(values []int64, c Case) Arm
}

// Param is the value of the named case parameter, and false when the case does not carry it.
func (c Case) Param(name string) (int64, bool) {
	for _, p := range c.Params {
		if p.Name == name {
			return p.Value, true
		}
	}
	return 0, false
}

// Spec describes one comparison. Run must build a fresh world for every call and use only the
// case's own seed. Claim is for kind "cost" only.
type Spec struct {
	Kind         string
	Without      string
	With         string
	Distribution string
	Metrics      []Metric
	Cases        []Case
	Run          func(c Case, with bool) Arm
	Claim        func(without, with []Arm) (ok bool, statement string)
	Sweep        *Sweep       // optional
	Params       []ParamSweep // optional, kind "cost" only
}

// MetricRange is the spread of one metric over a group of cases; Median is the lower median.
type MetricRange struct {
	Name   string `json:"name"`
	Min    int64  `json:"min"`
	N      int64  `json:"n"` // values the spread covers
	Median int64  `json:"median"`
	Max    int64  `json:"max"`
}

// MarshalJSON leaves min, median and max out when the spread covers no values.
func (m MetricRange) MarshalJSON() ([]byte, error) {
	if m.N == 0 {
		return json.Marshal(struct {
			Name string `json:"name"`
			N    int64  `json:"n"`
		}{m.Name, m.N})
	}
	type plain MetricRange
	return json.Marshal(plain(m))
}

// Summary totals one group of cases for one arm.
type Summary struct {
	Cases     int64         `json:"cases"`
	Correct   int64         `json:"correct"`
	Errors    int64         `json:"errors"`
	Acked     int64         `json:"acked"`
	Attempted int64         `json:"attempted"`
	Metrics   []MetricRange `json:"metrics"`
}

// ArmReport is one arm over all cases and over the fault and no-fault groups.
type ArmReport struct {
	All     Summary `json:"all"`
	Fault   Summary `json:"fault"`
	NoFault Summary `json:"no_fault"`
}

// Arms holds both arms' reports.
type Arms struct {
	Without ArmReport `json:"without"`
	With    ArmReport `json:"with"`
}

// ClaimResult is the verdict of a cost comparison's stated bound.
type ClaimResult struct {
	OK        bool   `json:"ok"`
	Statement string `json:"statement"`
}

// SweepRow is one parameter combination over the fault cases. Completed counts the cases in which
// every operation the case attempted finished, so a row that is correct only by doing nothing shows.
type SweepRow struct {
	Values    []int64 `json:"values"`
	Cases     int64   `json:"cases"`
	Correct   int64   `json:"correct"`
	Completed int64   `json:"completed"`
}

// SweepReport lists the swept parameters and one row per combination.
type SweepReport struct {
	Total  int64        `json:"total,omitempty"`
	Params []SweepParam `json:"params"`
	Rows   []SweepRow   `json:"rows"`
}

// Report is the whole comparison; its field order is the file's field order.
type Report struct {
	Kind         string        `json:"kind"`
	Without      string        `json:"without"`
	With         string        `json:"with"`
	Distribution string        `json:"distribution"`
	Metrics      []Metric      `json:"metrics"`
	Arms         Arms          `json:"arms"`
	Claim        *ClaimResult  `json:"claim,omitempty"`
	Sweep        *SweepReport  `json:"sweep,omitempty"`
	Params       []ParamReport `json:"params,omitempty"`
}

// JSON renders the report with two-space indentation and a trailing newline.
func (r Report) JSON() ([]byte, error) {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Validate rejects a spec that cannot give a trustworthy comparison.
func Validate(s Spec) error {
	if s.Kind != KindSafety && s.Kind != KindCost {
		return fmt.Errorf("compare: unknown kind %q", s.Kind)
	}
	if s.Run == nil {
		return errors.New("compare: Run is missing")
	}
	if err := validateText(s); err != nil {
		return err
	}
	if err := validateMetrics(s.Metrics); err != nil {
		return err
	}
	if err := validateCases(s); err != nil {
		return err
	}
	switch {
	case s.Kind == KindCost && s.Claim == nil:
		return errors.New("compare: a cost comparison needs Claim")
	case s.Kind == KindSafety && s.Claim != nil:
		return errors.New("compare: a safety comparison must not set Claim")
	}
	if err := validateSweep(s); err != nil {
		return err
	}
	return validateParams(s)
}

func validateSweep(s Spec) error {
	sw := s.Sweep
	if sw == nil {
		return nil
	}
	if sw.Run == nil {
		return errors.New("compare: Sweep.Run is missing")
	}
	if len(sw.Params) == 0 {
		return errors.New("compare: a sweep needs at least one parameter")
	}
	if sw.Total < 0 {
		return fmt.Errorf("compare: Sweep.Total is %d, want 0 or more", sw.Total)
	}
	rows := 1
	for _, p := range sw.Params {
		if p.Name == "" {
			return errors.New("compare: a sweep parameter name is empty")
		}
		if len(p.Values) < minSweepValues {
			return fmt.Errorf("compare: sweep parameter %q needs at least %d values, got %d", p.Name, minSweepValues, len(p.Values))
		}
		if hasDuplicate(p.Values) {
			return fmt.Errorf("compare: sweep parameter %q repeats a value", p.Name)
		}
		rows *= len(p.Values)
		if rows > maxSweepRows {
			return fmt.Errorf("compare: a sweep has at most %d rows", maxSweepRows)
		}
	}
	if !slices.ContainsFunc(s.Cases, func(c Case) bool { return c.Fault }) {
		return errors.New("compare: a sweep needs at least one fault case")
	}
	return nil
}

func hasDuplicate(values []int64) bool {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return len(slices.Compact(sorted)) != len(sorted)
}

func validateText(s Spec) error {
	for _, f := range []struct{ name, value string }{{"Without", s.Without}, {"With", s.With}, {"Distribution", s.Distribution}} {
		if strings.TrimSpace(f.value) == "" {
			return fmt.Errorf("compare: %s is empty", f.name)
		}
	}
	return nil
}

func validateMetrics(ms []Metric) error {
	if len(ms) < 1 || len(ms) > maxMetrics {
		return fmt.Errorf("compare: needs 1 to %d metrics, got %d", maxMetrics, len(ms))
	}
	names := []string{}
	for _, m := range ms {
		if m.Name == "" {
			return errors.New("compare: a metric name is empty")
		}
		if slices.Contains(names, m.Name) {
			return fmt.Errorf("compare: duplicate metric name %q", m.Name)
		}
		names = append(names, m.Name)
		if m.Better != "lower" && m.Better != "higher" {
			return fmt.Errorf("compare: metric %q has Better %q, want lower or higher", m.Name, m.Better)
		}
	}
	return nil
}

func validateCases(s Spec) error {
	seen := []string{}
	noFault := 0
	if len(s.Cases) > maxCases {
		return fmt.Errorf("compare: at most %d cases, got %d", maxCases, len(s.Cases))
	}
	if s.Kind == KindCost && len(s.Cases) == 0 {
		return errors.New("compare: a cost comparison needs at least one case")
	}
	for _, c := range s.Cases {
		if c.ID == "" {
			return errors.New("compare: a case id is empty")
		}
		if slices.Contains(seen, c.ID) {
			return fmt.Errorf("compare: duplicate case id %q", c.ID)
		}
		seen = append(seen, c.ID)
		if !c.Fault {
			noFault++
		}
	}
	if s.Kind == KindSafety && len(s.Cases) < minSafetyCases {
		return fmt.Errorf("compare: a safety comparison needs at least %d cases, got %d", minSafetyCases, len(s.Cases))
	}
	if s.Kind == KindSafety && noFault == len(s.Cases) {
		return errors.New("compare: a safety comparison needs at least one fault case")
	}
	if s.Kind == KindSafety && noFault == 0 {
		return errors.New("compare: a safety comparison needs at least one no-fault case")
	}
	return nil
}

// Results runs every case on both arms and summarises. It fails when the spec is invalid or
// an arm returns a Values slice that does not line up with Metrics.
func Results(s Spec) (Report, error) {
	if err := Validate(s); err != nil {
		return Report{}, err
	}
	without, with := make([]Arm, len(s.Cases)), make([]Arm, len(s.Cases))
	for i, c := range s.Cases {
		without[i], with[i] = s.Run(c, false), s.Run(c, true)
		for _, a := range []Arm{without[i], with[i]} {
			if err := checkArm(c, a, len(s.Metrics)); err != nil {
				return Report{}, err
			}
		}
	}
	r := Report{
		Kind: s.Kind, Without: s.Without, With: s.With, Distribution: s.Distribution, Metrics: s.Metrics,
		Arms: Arms{Without: armReport(s, without), With: armReport(s, with)},
	}
	if s.Claim != nil {
		ok, statement := s.Claim(without, with)
		r.Claim = &ClaimResult{OK: ok, Statement: strings.TrimSpace(statement)}
	}
	if s.Sweep != nil {
		sweep, err := runSweep(s)
		if err != nil {
			return Report{}, err
		}
		r.Sweep = &sweep
	}
	r.Params = paramReports(s, without, with)
	return r, nil
}

// runSweep runs every parameter combination over the fault cases.
func runSweep(s Spec) (SweepReport, error) {
	report := SweepReport{Total: s.Sweep.Total, Params: s.Sweep.Params}
	for _, values := range combinations(s.Sweep.Params) {
		row := SweepRow{Values: values}
		for _, c := range s.Cases {
			if !c.Fault {
				continue
			}
			a := s.Sweep.Run(values, c)
			if err := checkArm(c, a, len(s.Metrics)); err != nil {
				return SweepReport{}, err
			}
			row.Cases++
			if a.Err == "" && a.Correct {
				row.Correct++
			}
			if a.Err == "" && a.Attempted > 0 && a.Acked == a.Attempted {
				row.Completed++
			}
		}
		report.Rows = append(report.Rows, row)
	}
	return report, nil
}

// combinations lists every choice of one value per parameter, the first parameter changing slowest.
func combinations(params []SweepParam) [][]int64 {
	out := [][]int64{{}}
	for _, p := range params {
		var next [][]int64
		for _, prefix := range out {
			for _, v := range p.Values {
				next = append(next, append(slices.Clone(prefix), v))
			}
		}
		out = next
	}
	return out
}

func checkArm(c Case, a Arm, metrics int) error {
	switch {
	case a.Events > maxEvents:
		return fmt.Errorf("compare: case %s took %d events, over the %d cap", c.ID, a.Events, maxEvents)
	case a.Err != "":
		return nil // an errored arm contributes only its error, so its values are not read
	case len(a.Values) != metrics:
		return fmt.Errorf("compare: case %s returned %d values for %d metrics", c.ID, len(a.Values), metrics)
	case a.Absent != nil && len(a.Absent) != metrics:
		return fmt.Errorf("compare: case %s returned %d Absent flags for %d metrics", c.ID, len(a.Absent), metrics)
	}
	return nil
}

func armReport(s Spec, arms []Arm) ArmReport {
	return ArmReport{
		All:     summarise(s, arms, func(Case) bool { return true }),
		Fault:   summarise(s, arms, func(c Case) bool { return c.Fault }),
		NoFault: summarise(s, arms, func(c Case) bool { return !c.Fault }),
	}
}

func summarise(s Spec, arms []Arm, in func(Case) bool) Summary {
	var sum Summary
	columns := make([][]int64, len(s.Metrics))
	for i, c := range s.Cases {
		if !in(c) {
			continue
		}
		a := arms[i]
		sum.Cases++
		if a.Err != "" {
			sum.Errors++
			continue
		}
		sum.Acked += a.Acked
		sum.Attempted += a.Attempted
		if a.Correct {
			sum.Correct++
		}
		for m, v := range a.Values {
			if a.Absent == nil || !a.Absent[m] {
				columns[m] = append(columns[m], v)
			}
		}
	}
	sum.Metrics = make([]MetricRange, len(s.Metrics))
	for m, metric := range s.Metrics {
		sum.Metrics[m] = spread(metric.Name, columns[m])
	}
	return sum
}

func spread(name string, values []int64) MetricRange {
	if len(values) == 0 {
		return MetricRange{Name: name}
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return MetricRange{Name: name, N: int64(len(values)), Min: sorted[0], Median: sorted[(len(sorted)-1)/2], Max: sorted[len(sorted)-1]}
}
