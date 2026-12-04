"""The recorded run of a pattern as the page shows it: the plain-words sentence of each step, the data the step
player reads, and the static markup (the sequence diagrams and, for readers without scripts, a list of the sentences).

Traces are read from `patterns/<id>/trace-<scenario>.json` behind the Tree interface. A pattern without both trace
files simply has no player; the `traces` check is what insists they exist."""
import json
from html import escape

from diagram import message_words, render_sequence, step_detail, step_kind

SCENARIOS = ("without", "with")
HEADINGS = {"without": "Without", "with": "With"}


def load_traces(tree):
    """{pattern id: {scenario: trace}} for each pattern that has a parseable trace file for both scenarios."""
    names = set(tree.paths())
    found = {}
    for path in sorted(names):
        parts = path.split("/")
        if len(parts) != 3 or parts[0] != "patterns" or parts[2] != "trace-without.json":
            continue
        pid = parts[1]
        pair = {}
        for scenario in SCENARIOS:
            name = f"patterns/{pid}/trace-{scenario}.json"
            if name in names:
                pair[scenario] = parse_trace(tree.read_bytes(name))
        if len(pair) == len(SCENARIOS) and all(pair.values()):
            found[pid] = pair
    return found


def parse_trace(raw):
    """The trace object, or None when it is not the shape the page reads."""
    try:
        doc = json.loads(raw.decode("utf-8"))
    except (ValueError, UnicodeDecodeError):
        return None
    ok = isinstance(doc, dict) and isinstance(doc.get("steps"), list) and isinstance(doc.get("stages"), list)
    return doc if ok else None


def stage_labels(trace, flow):
    """The label of each stage of the trace, from the pattern's flow; an unknown tag shows as itself."""
    by_tag = {stage["tag"]: stage["label"] for stage in flow}
    return [by_tag.get(stage["tag"], stage["tag"]) for stage in trace["stages"]]


def sentence(step, flow_labels):
    """One step in plain words. src/player.js builds the same sentences (tests/fixtures/sentences.json pins both)."""
    kind, detail, lane = step_kind(step), step_detail(step), step["lane"]
    to = step.get("to", "")
    message = message_words(detail) if kind in ("send", "deliver", "drop") else ""
    given = f", input {step['input']}" if step.get("input") else ""
    fault = (detail or "fault").capitalize()
    where = f"between {lane} and {to}" if to else f"on {lane}"
    text = {
        "send": f"{lane} sends {message} to {to}{given}",
        "deliver": f"{to} receives {message} from {lane}{given}",
        "drop": f"{lane}'s {message} to {to} is lost{given}",
        "fault-start": f"{fault} starts {where}",
        "fault-end": f"{fault} ends {where}",
        "crash": f"{lane} crashes",
        "restart": f"{lane} restarts",
        "mark": f"Stage begins: {flow_labels.get(detail, detail)}",
        "disk": f"{lane} touches its disk ({detail})",
        "result": f"{lane} reports a result ({detail})",
    }.get(kind, f"{lane}: {step['name']}")
    if not text.endswith((".", "!", "?")) and not (kind == "mark" and not step.get("note")):
        text += "."
    note = step.get("note", "")
    if note == "window start":
        return text + " The recording starts here."
    return f"{text} Note: {note}." if note else text


def sentences_of(trace, flow):
    labels = {stage["tag"]: stage["label"] for stage in flow}
    return {step["n"]: sentence(step, labels) for step in trace["steps"]}


def payload(trace, flow):
    """What the step player reads: each step (only the fields it needs; the player writes the sentence), the stages with
    labels, the window."""
    owner = {}
    for index, stage in enumerate(trace["stages"]):
        owner.update({n: index for n in range(stage["first"], stage["last"] + 1)})
    steps = []
    for step in trace["steps"]:
        row = {"n": step["n"], "at": step["at"], "lane": step["lane"], "kind": step_kind(step), "name": step["name"],
               "stage": owner.get(step["n"], 0)}
        row.update({k: step[k] for k in ("to", "input", "note") if step.get(k)})
        steps.append(row)
    labels = stage_labels(trace, flow)
    stages = [{"tag": s["tag"], "label": labels[i], "first": s["first"], "last": s["last"]} for i, s in enumerate(trace["stages"])]
    out = {"steps": steps, "stages": stages}
    if trace.get("window"):
        out["window"] = trace["window"]
    return out


def traces_payload(p, traces):
    """{scenario: payload} for a pattern's traces, or None when it has none."""
    pair = traces.get(p["id"]) if traces else None
    return {s: payload(pair[s], p["flow"]) for s in SCENARIOS} if pair else None


def caption(trace):
    window = trace.get("window")
    if not window:
        return "The whole run is shown."
    return f"Showing {window[0]}-{window[1]} ms of the run."


def render_sentence_list(trace, flow):
    """The no-script reading: every stage with the sentences of its steps, in order."""
    texts = sentences_of(trace, flow)
    labels = stage_labels(trace, flow)
    items = []
    for index, stage in enumerate(trace["stages"]):
        lines = "".join(f"<li>{escape(texts[n])}</li>" for n in range(stage["first"], stage["last"] + 1) if n in texts)
        items.append(f"<li>{escape(labels[index])}<ol>{lines}</ol></li>")
    return f'<ol class="trace-list">{"".join(items)}</ol>'


LEGEND = (
    ("seq-key-arrow", '<line x1="2" y1="6" x2="20" y2="6" class="shaft"/><path class="head" d="M26,6l-8,-4v8z"/>', "an arrow is a message"),
    ("seq-key-drop", '<line x1="2" y1="6" x2="20" y2="6" class="shaft dashed"/><path class="cross" d="M20,1l10,10m0,-10l-10,10"/>', "dashed with a cross is a message that was lost"),
    ("seq-key-fault", '<rect x="8" y="0" width="12" height="12" class="fault"/>', "a shaded bar is a fault, named beside it"),
    ("seq-key-stage", '<path class="mark" d="M14,0l6,6l-6,6l-6,-6z"/>', "a green diamond is where a stage begins"),
)


def render_legend():
    items = "".join(
        f'<li class="{cls}"><svg class="seq-key" viewBox="0 0 32 12" aria-hidden="true">{glyph}</svg> {escape(words)}</li>'
        for cls, glyph, words in LEGEND
    )
    return f'<ul class="seq-legend" aria-label="How to read the diagram">{items}</ul>'


def render_scenario(p, scenario, trace):
    labels = stage_labels(trace, p["flow"])
    svg = render_sequence(p["id"], scenario, trace, p["lanes"], labels, sentences_of(trace, p["flow"]))
    return (
        f'<section class="trace-scn" data-scenario="{scenario}"><h5>{HEADINGS[scenario]}</h5>'
        f'<div class="seq-box">{svg}</div>{render_sentence_list(trace, p["flow"])}</section>'
    )


def render_trace(p, traces):
    """The diagram and player block of step 3; empty for a pattern without traces. Scripts add the controls."""
    pair = traces.get(p["id"]) if traces else None
    if not pair:
        return ""
    sections = "".join(render_scenario(p, s, pair[s]) for s in SCENARIOS)
    return (
        f'<div class="trace block" data-pattern="{escape(p["id"])}">'
        '<h4>The recorded run, step by step</h4>'
        f'<p class="muted trace-caption">{escape(caption(pair["without"]))}</p>'
        f'<div class="trace-scenarios">{sections}</div>{render_legend()}</div>'
    )
