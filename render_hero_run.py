"""The recorded run in the hero: the pattern the page opens on and the static diagram of its `without` run, cut at the
gate (the last step before the final stage, which holds the outcome). Scripts replace the figure with a player that
plays the run up to the gate and holds there until the reader predicts; without scripts the cut diagram is what shows.
`gate_index`, `HERO_MIN_STEPS` and the pick mirror src/hero.js and src/predict.js; tests/fixtures/hero_gate.json holds the cases both languages must agree on."""
from html import escape

from diagram import render_sequence
from trace_view import sentences_of, stage_labels

HERO_MIN_STEPS = 6
MIN_PLAYABLE_STEPS = 2


def gate_index(trace):
    """Index of the step the hero's run holds at; the same rule as `gateIndex` in src/hero.js."""
    steps, stages = trace["steps"], trace["stages"]
    at = next((i for i, s in enumerate(steps) if s["n"] == stages[-1]["first"]), -1) if len(stages) > 1 else -1
    gate = at - 1 if at > 0 else len(steps) - 2
    return max(0, min(gate, len(steps) - 1))


def without_trace(p, traces):
    pair = traces.get(p["id"]) if traces else None
    return pair["without"] if pair else None


def hero_pattern(patterns, traces):
    """The pattern the page opens on for a reader with no answers: the first whose without run has at least
    HERO_MIN_STEPS steps, else the first with MIN_PLAYABLE_STEPS, else the first pattern; the same pick as `heroChoice`
    in src/predict.js."""
    def steps(p):
        trace = without_trace(p, traces)
        return len(trace["steps"]) if trace else 0

    for floor in (HERO_MIN_STEPS, MIN_PLAYABLE_STEPS):
        found = next((p for p in patterns if steps(p) >= floor), None)
        if found:
            return found
    return patterns[0]


def render_hero_run(p, traces):
    """The figure for the hero's run; empty for a pattern without traces."""
    trace = without_trace(p, traces)
    if not trace:
        return ""
    keep = trace["steps"][: gate_index(trace) + 1]
    cut = {"steps": keep, "stages": trace["stages"]}
    svg = render_sequence(f"hero-{p['id']}", "without", cut, p["lanes"], stage_labels(trace, p["flow"]), sentences_of(trace, p["flow"]))
    note = f"The run without the pattern, up to step {len(keep)} of {len(trace['steps'])}: the step before the outcome."
    return (
        f'<figure class="hero-run" data-pattern="{escape(p["id"])}"><div class="seq-box hero-box">{svg}</div>'
        f'<figcaption class="muted">{escape(note)}</figcaption></figure>'
    )
