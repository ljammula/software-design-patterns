package compare

import (
	"errors"
	"fmt"
	"slices"
)

const minParamValues = 3

// ParamSweep asks for a cost comparison's medians at each value of one case parameter, so the page can show
// where the pattern wins and where it loses. Every case must carry the parameter, and it must take at
// least minParamValues values.
//
// A value "loses" when the with arm's median is worse than the without arm's median, as each metric's
// Better says: on ClaimMetric when it is set, else on any metric.
type ParamSweep struct {
	Name        string
	ClaimMetric string
}

// ParamRow is one value of a swept parameter: both arms' median of each metric, in Metrics order.
type ParamRow struct {
	Value   int64   `json:"value"`
	Without []int64 `json:"without"`
	With    []int64 `json:"with"`
	Loses   bool    `json:"loses"`
	// Absent is true when an arm has no counted case at this value (every case errored), so no median
	// exists and Loses was not evaluated.
	Absent bool `json:"absent,omitempty"`
}

// ParamReport is one swept parameter's rows, in ascending value order.
type ParamReport struct {
	Name        string     `json:"name"`
	Rows        []ParamRow `json:"rows"`
	ClaimMetric string     `json:"claim_metric,omitempty"`
}

func validateParams(s Spec) error {
	if len(s.Params) == 0 {
		return nil
	}
	if s.Kind != KindCost {
		return errors.New("compare: Params are for a cost comparison only")
	}
	var seen []string
	for _, p := range s.Params {
		if p.Name == "" || slices.Contains(seen, p.Name) {
			return fmt.Errorf("compare: swept parameter name %q is empty or repeated", p.Name)
		}
		seen = append(seen, p.Name)
		if p.ClaimMetric != "" && !slices.ContainsFunc(s.Metrics, func(m Metric) bool { return m.Name == p.ClaimMetric }) {
			return fmt.Errorf("compare: swept parameter %q names unknown claim metric %q", p.Name, p.ClaimMetric)
		}
		if err := validateParamValues(s, p.Name); err != nil {
			return err
		}
	}
	return nil
}

func validateParamValues(s Spec, name string) error {
	var values []int64
	for _, c := range s.Cases {
		v, ok := c.Param(name)
		if !ok {
			return fmt.Errorf("compare: case %s lacks swept parameter %q", c.ID, name)
		}
		if !slices.Contains(values, v) {
			values = append(values, v)
		}
	}
	if len(values) < minParamValues {
		return fmt.Errorf("compare: swept parameter %q takes %d values, needs at least %d", name, len(values), minParamValues)
	}
	return nil
}

// paramReports builds each swept parameter's rows from the arms Results already ran.
func paramReports(s Spec, without, with []Arm) []ParamReport {
	var out []ParamReport
	for _, p := range s.Params {
		rep := ParamReport{Name: p.Name, ClaimMetric: p.ClaimMetric}
		for _, v := range paramValues(s.Cases, p.Name) {
			in := func(c Case) bool { got, _ := c.Param(p.Name); return got == v }
			row := ParamRow{Value: v}
			var nw, nv int64
			row.Without, nw = medians(s, without, in)
			row.With, nv = medians(s, with, in)
			row.Absent = nw == 0 || nv == 0
			if !row.Absent {
				row.Loses = worse(s.Metrics, p.ClaimMetric, row.Without, row.With)
			}
			rep.Rows = append(rep.Rows, row)
		}
		out = append(out, rep)
	}
	return out
}

func paramValues(cases []Case, name string) []int64 {
	var values []int64
	for _, c := range cases {
		if v, _ := c.Param(name); !slices.Contains(values, v) {
			values = append(values, v)
		}
	}
	slices.Sort(values)
	return values
}

// medians is each metric's lower median over the cases selected by in, as the summaries compute it,
// and how many of those cases ran without error.
func medians(s Spec, arms []Arm, in func(Case) bool) ([]int64, int64) {
	sum := summarise(s, arms, in)
	out := make([]int64, len(sum.Metrics))
	for i, m := range sum.Metrics {
		out[i] = m.Median
	}
	return out, sum.Cases - sum.Errors
}

// worse is true when the with arm's median is worse than the without arm's on the named metric, or on any
// metric when name is empty.
func worse(metrics []Metric, name string, without, with []int64) bool {
	for i, m := range metrics {
		if name != "" && m.Name != name {
			continue
		}
		if (m.Better == "lower" && with[i] > without[i]) || (m.Better == "higher" && with[i] < without[i]) {
			return true
		}
	}
	return false
}
