// Package trace turns a run's event log into a recorded step trace: a small integer-only JSON
// document the sequence diagram and the step player read.
package trace

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/ljammula/software-design-patterns/sim"
)

// Limits on one recorded trace.
const (
	Schema     = 1
	MaxSteps   = 60
	MaxBytes   = 40 * 1024
	MaxInput   = 2000
	cutSuffix  = "... [cut]"
	sourceKind = "simulated"
	indentUnit = "  "
	markerKind = sim.KindMark
)

// DefaultKinds are the event kinds a trace keeps unless the pattern names its own.
var DefaultKinds = []string{
	sim.KindSend, sim.KindDeliver, sim.KindDrop, sim.KindFaultStart, sim.KindFaultEnd,
	sim.KindCrash, sim.KindRestart, sim.KindDisk, sim.KindResult, sim.KindMark,
}

// Meta is what a trace says about its run besides the events.
type Meta struct {
	Pattern  string
	Scenario string
	Seed     uint64
	SHA      string
	Stdout   string
	Outcome  string
}

// Step is one kept event.
type Step struct {
	N     int    `json:"n"`
	At    int64  `json:"at"`
	Lane  string `json:"lane"`
	Name  string `json:"name"`
	To    string `json:"to,omitempty"`
	Input string `json:"input,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Stage is a run of steps from one mark to the step before the next.
type Stage struct {
	Tag   string `json:"tag"`
	First int    `json:"first"`
	Last  int    `json:"last"`
}

// Trace is the recorded file.
type Trace struct {
	Schema        int     `json:"schema"`
	Source        string  `json:"source"`
	Pattern       string  `json:"pattern"`
	Scenario      string  `json:"scenario"`
	Seed          uint64  `json:"seed"`
	Window        []int64 `json:"window,omitempty"`
	ExampleSHA256 string  `json:"example_sha256"`
	Stdout        string  `json:"stdout"`
	Outcome       string  `json:"outcome"`
	Steps         []Step  `json:"steps"`
	Stages        []Stage `json:"stages"`
}

// File is one source file of a pattern folder.
type File struct {
	Name string
	Data []byte
}

// ExampleSHA is the sha256 of a pattern folder's non-test .go files, given in name order. Each file adds
// its name, a NUL byte, its length in decimal, a NUL byte and its content, so moving text between files
// or renaming one changes the hash.
func ExampleSHA(files []File) string {
	h := sha256.New()
	for _, f := range files {
		h.Write([]byte(f.Name + "\x00" + strconv.Itoa(len(f.Data)) + "\x00"))
		h.Write(f.Data)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// Options choose which events a trace keeps.
type Options struct {
	Kinds  []string // event kinds to keep; nil means DefaultKinds. Marks are always kept: stages come from them.
	Window []int64  // optional [from, to] in virtual ms, both inclusive; only events inside it are kept
}

// Validate rejects an empty kind list and a window that is not two ordered times.
func (o Options) Validate() error {
	if o.Kinds != nil && len(o.Kinds) == 0 {
		return fmt.Errorf("trace_filter is empty: name at least one event kind or leave it out")
	}
	if o.Window != nil && (len(o.Window) != 2 || o.Window[0] > o.Window[1]) {
		return fmt.Errorf("trace window must be [from, to] with from <= to, got %v", o.Window)
	}
	return nil
}

// Build records the events as a trace and renders it. It fails when the trace is over the step or size
// cap, so a pattern with a long log must name a smaller set of kinds or a window.
func Build(m Meta, events []sim.Event, opts Options) ([]byte, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if opts.Kinds == nil {
		opts.Kinds = DefaultKinds
	}
	events, anchor := kept(events, opts)
	steps := stepsOf(events, anchor != "")
	if len(steps) > MaxSteps {
		return nil, fmt.Errorf("trace %s/%s has %d steps, over the cap of %d: set example.trace_filter or example.trace_window", m.Pattern, m.Scenario, len(steps), MaxSteps)
	}
	t := Trace{
		Schema: Schema, Source: sourceKind, Pattern: m.Pattern, Scenario: m.Scenario, Seed: m.Seed, Window: opts.Window,
		ExampleSHA256: m.SHA, Stdout: m.Stdout, Outcome: m.Outcome, Steps: steps, Stages: stagesOf(events, anchor),
	}
	b, err := json.MarshalIndent(t, "", indentUnit)
	if err != nil {
		return nil, err
	}
	b = append(b, '\n')
	if len(b) > MaxBytes {
		return nil, fmt.Errorf("trace %s/%s is %d bytes, over the cap of %d", m.Pattern, m.Scenario, len(b), MaxBytes)
	}
	return b, nil
}

// kept is the events the options keep, in order, and the tag of the stage in progress at the start of the
// window: the last mark before it, when the first kept event is not itself a mark. The tag is "" otherwise.
func kept(events []sim.Event, opts Options) ([]sim.Event, string) {
	var out []sim.Event
	last := ""
	for _, e := range events {
		if e.Kind == markerKind && opts.Window != nil && e.At < opts.Window[0] {
			last = e.Name
		}
		if (e.Kind == markerKind || slices.Contains(opts.Kinds, e.Kind)) && inWindow(e.At, opts.Window) {
			out = append(out, e)
		}
	}
	if len(out) == 0 || out[0].Kind == markerKind {
		last = ""
	}
	return out, last
}

func inWindow(at int64, w []int64) bool { return w == nil || (at >= w[0] && at <= w[1]) }

// windowStartNote labels the first step when a stage that began before the window is still in progress.
const windowStartNote = "window start"

func stepsOf(events []sim.Event, anchored bool) []Step {
	steps := []Step{}
	for _, e := range events {
		steps = append(steps, Step{
			N: len(steps) + 1, At: e.At, Lane: cut(e.Node), Name: cut(nameOf(e)), To: cut(e.To), Input: cut(e.Data),
		})
	}
	if anchored {
		steps[0].Note = windowStartNote
	}
	return steps
}

func nameOf(e sim.Event) string {
	if e.Name == "" {
		return e.Kind
	}
	return e.Kind + " " + e.Name
}

// cut shortens s to MaxInput characters, ending with a visible suffix when it was cut.
func cut(s string) string {
	r := []rune(s)
	if len(r) <= MaxInput {
		return s
	}
	return string(r[:MaxInput-len([]rune(cutSuffix))]) + cutSuffix
}

// stagesOf lists one stage per mark: it starts at the mark's step and ends before the next mark. A
// non-empty anchor adds a first stage with that tag, starting at step 1; without one, the first stage
// is stretched back to step 1 so that the stages cover every step.
func stagesOf(events []sim.Event, anchor string) []Stage {
	stages := []Stage{}
	if anchor != "" {
		stages = append(stages, Stage{Tag: anchor, First: 1})
	}
	for i, e := range events {
		if e.Kind != markerKind {
			continue
		}
		if len(stages) > 0 {
			stages[len(stages)-1].Last = i
		}
		stages = append(stages, Stage{Tag: e.Name, First: i + 1})
	}
	if len(stages) > 0 {
		stages[0].First = 1 // steps before the first mark (fault starts, for one) belong to the first stage
		stages[len(stages)-1].Last = len(events)
	}
	return stages
}
