package main

import (
	"fmt"
	"slices"

	"github.com/ljammula/software-design-patterns/sim"
	"github.com/ljammula/software-design-patterns/sim/compare"
)

const (
	caseCount      = 40
	faultCaseCount = 30
	firstSeed      = 3001
	sheets         = 5
	crashLoMs      = 10
	crashHiMs      = 140
	downLoMs       = 100
	downHiMs       = 500
	readLoMs       = 250
	readHiMs       = 1000
)

// Param names: when the job crashes (0 for no crash), how long it stays down, and the three read times.
const (
	paramCrashAt = "crash_at_ms"
	paramDownFor = "down_for_ms"
	paramRead1   = "read_1_ms"
	paramRead2   = "read_2_ms"
	paramRead3   = "read_3_ms"
)

var readParams = []string{paramRead1, paramRead2, paramRead3}

// Correct is the one invariant: every read finished and saw the sheets of one edition, whole old or whole new.
// want is the number of reads the case schedules.
func Correct(o Outcome, want int) bool {
	if len(o.Reads) != want {
		return false
	}
	return !slices.ContainsFunc(o.Reads, func(r Read) bool { return !r.Whole() })
}

// Comparison is overwriting in place against a new folder and a pointer move.
func (pattern) Comparison() compare.Spec {
	return compare.Spec{
		Kind:    compare.KindSafety,
		Without: "overwrite the sheets in place",
		With:    "write a new folder, then move a pointer",
		Distribution: "Each fault case crashes the job once, at a time drawn evenly " +
			"from 10 to 140 ms, " +
			"and restarts it a time drawn evenly from 100 to 500 ms later; " +
			"after a restart the job begins again from the first sheet. " +
			"Every case, with or without a crash, has the reader fetch the " +
			"whole guide three times, " +
			"at times drawn evenly from 250 to 1000 ms. " +
			"The job normally finishes before 250 ms, so a case with no " +
			"crash has no read during an update. " +
			"A crash at the very start leaves nothing written, so some fault " +
			"cases cannot fail. " +
			"The ten no-fault cases have no crash.",
		Metrics: []compare.Metric{
			{Name: "messages", Unit: "messages", Better: "lower"},
			{Name: "virtual_ms_to_new_edition", Unit: "ms", Better: "lower"},
			{Name: "sheet_files_stored", Unit: "files", Better: "lower"},
		},
		Cases: drawCases(),
		Run:   runCase,
	}
}

func drawCases() []compare.Case {
	cases := make([]compare.Case, caseCount)
	for i := range cases {
		seed := uint64(firstSeed + i)
		fault := i < faultCaseCount
		cases[i] = compare.Case{ID: fmt.Sprintf("o%02d", i+1), Seed: seed, Fault: fault, Params: drawParams(seed, fault)}
	}
	return cases
}

// drawParams draws a case's crash and read times from the case's own seed, in a fixed order.
func drawParams(seed uint64, fault bool) []compare.Param {
	w := sim.NewWorld(seed, sim.Options{})
	f, r := w.Stream("faults"), w.Stream("workload")
	crash, down := f.Between(crashLoMs, crashHiMs), f.Between(downLoMs, downHiMs)
	if !fault {
		crash, down = 0, 0
	}
	reads := []int64{r.Between(readLoMs, readHiMs), r.Between(readLoMs, readHiMs), r.Between(readLoMs, readHiMs)}
	slices.Sort(reads)
	params := []compare.Param{{Name: paramCrashAt, Value: crash}, {Name: paramDownFor, Value: down}}
	for i, name := range readParams {
		params = append(params, compare.Param{Name: name, Value: reads[i]})
	}
	return params
}

func param(c compare.Case, name string) int64 {
	v, _ := c.Param(name)
	return v
}

// caseFaults is the job crash a fault case draws, as the same fault the example uses.
func caseFaults(c compare.Case) []sim.Fault {
	at := param(c, paramCrashAt)
	if at == 0 {
		return nil
	}
	return []sim.Fault{sim.Crash(jobNode, at, at+param(c, paramDownFor))}
}

func configFor(c compare.Case, publish bool) Config {
	var at []int64
	for _, name := range readParams {
		at = append(at, param(c, name))
	}
	return Config{Publish: publish, Sheets: sheets, ReadAt: at}
}

func runCase(c compare.Case, with bool) compare.Arm { return armFor(c, with, 0) }

// armFor runs one case; maxEvents 0 means the world's default cap.
func armFor(c compare.Case, with bool, maxEvents int64) compare.Arm {
	cfg := configFor(c, with)
	out, w := Scenario(c.Seed, cfg, caseFaults(c), maxEvents)
	arm := compare.Arm{
		Correct:   Correct(*out, len(cfg.ReadAt)),
		Acked:     int64(len(out.Reads)),
		Attempted: int64(len(cfg.ReadAt)),
		Values:    []int64{w.Metrics.Get("messages"), out.PublishedAt, int64(out.Files)},
		Absent:    []bool{false, !out.Published, false},
		Events:    w.Processed(),
	}
	if w.Overflow() {
		arm.Err = "event cap reached"
	}
	return arm
}
