"""HTML for the pages: the pattern cards grouped by path, and each pattern unit with its six steps.

Everything here is static markup that reads without scripts. Scripts upgrade it: they hide the recorded run until
the reader has predicted, turn the options into a radio group, and show the review, search and progress bands."""
import html
import json

from catalogue import visible_chapters, visible_references
from checks.patterns import expect_blocks
from render_compare import render_compare, usable
from trace_view import render_trace, traces_payload
from render_levels import (
    Glossifier, level_mark, learn_first, render_basics, render_deep_dive, render_glosses, render_run_tabs,
)

STEPS = ("Predict", "Run", "Why", "Compare", "Practise", "Explain back")


def esc(value):
    return html.escape(str(value))


def known_ids(patterns):
    return {p["id"] for p in patterns}


def arms(p):
    """(Expect blocks) for a pattern's example.expect; the pattern check guarantees it parses."""
    parts, problem = expect_blocks(p["example"]["expect"])
    if problem:
        raise ValueError(f"{p['id']}: {problem}")
    return parts


def render_strip(lanes):
    """One small cell per lane: the pattern's identity, and the progress mark scripts fill."""
    names = [lane["name"] for lane in lanes]
    cells = "".join(f'<li class="cell">{esc(n)}</li>' for n in names)
    label = "Lanes: " + ", ".join(names)
    return f'<ul class="strip" data-lanes="{len(names)}" aria-label="{esc(label)}">{cells}</ul>'


def card(p, titles):
    mark = level_mark(p["level"]) if p.get("level") in (1, 2, 3) else ""
    return (
        f'<li><a class="card" href="p/{esc(p["id"])}.html" data-id="{esc(p["id"])}">{render_strip(p["lanes"])}'
        f'<span class="card-title">{esc(p["title"])}</span>{mark}'
        f'<span class="card-summary">{esc(p["predict"]["question"])}</span>'
        f'{learn_first(p.get("requires", []), titles)}</a></li>'
    )


def card_groups(patterns, paths):
    """[(id, title, summary, [pattern])] in paths.json order, then the patterns in no path; empty groups are left out."""
    by_id = {p["id"]: p for p in patterns}
    placed = set()
    groups = []
    for path in paths:
        members = [by_id[i] for i in path.get("patterns", []) if i in by_id and i not in placed]
        placed.update(p["id"] for p in members)
        groups.append((path["id"], path["title"], path.get("summary", ""), members))
    groups.append(("other", "Other patterns", "", [p for p in patterns if p["id"] not in placed]))
    return [g for g in groups if g[3]]


def render_group(group, titles):
    gid, title, summary, members = group
    blurb = f'<p class="muted">{esc(summary)}</p>' if summary else ""
    return (
        f'<section class="path-group" id="path-{esc(gid)}" aria-labelledby="path-{esc(gid)}-h"><h3 id="path-{esc(gid)}-h">{esc(title)}</h3>'
        f'{blurb}<ul class="cards">{"".join(card(p, titles) for p in members)}</ul></section>'
    )


def render_map(patterns, paths=()):
    """The catalogue: one group of cards per learning path, then any pattern that is in no path."""
    if not patterns:
        return '<p class="muted">No patterns are written yet.</p>'
    titles = {p["id"]: p["title"] for p in patterns}
    return '<div id="cards">' + "".join(render_group(g, titles) for g in card_groups(patterns, paths)) + "</div>"


def block(heading, body):
    return f'<div class="block"><h4>{esc(heading)}</h4>{body}</div>'


def text_block(heading, text, gloss=None):
    """A labelled paragraph; with a Glossifier the text is a div, since a popover (a details) cannot sit in a p."""
    if gloss is None:
        return block(heading, f"<p>{esc(text)}</p>")
    return block(heading, f'<div class="prose">{gloss.render(text)}</div>')


def pre(text, css="run", label=None):
    aria = f' aria-label="{esc(label)}"' if label else ""
    return f'<pre class="{css}" tabindex="0"{aria}>{esc(text)}</pre>'


def render_option(option):
    verdict, css = ("Right. ", "why right") if option["correct"] else ("Not this time. ", "why")
    return (
        f"<li><details><summary>{esc(option['text'])}</summary>"
        f'<p class="{css}">{esc(verdict + option["why"])}</p></details></li>'
    )


def render_options(p, css):
    return f'<ul class="{css}">' + "".join(render_option(o) for o in p["options"]) + "</ul>"


def render_why_prompt(predict):
    if not predict.get("why_prompt"):
        return ""
    return (
        f'<details class="why-prompt"><summary>{esc(predict["why_prompt"])}</summary>'
        f'<p>{esc(predict["why_answer"])}</p></details>'
    )


def render_setup(parts):
    return pre("\n\n".join(parts.setup), "run setup", "Setup") if parts.setup else ""


def glossed_pre(text, css, glosses):
    """A recorded-output block; with glosses, wrapped with the folded line-by-line meanings."""
    if not glosses:
        return pre(text, css)
    return f'<div class="arm-wrap">{pre(text, css)}{render_glosses(text, glosses)}</div>'


def render_reveal(p, parts, glosses=None):
    """The recorded run: both arms, then the conclusion. Scripts keep it hidden until the reader predicts."""
    conclusion = glossed_pre("\n\n".join(parts.conclusion), "run conclusion", glosses) if parts.conclusion else ""
    return (
        '<div class="reveal">'
        f'<div class="arms">{glossed_pre(parts.without, "run arm without", glosses)}'
        f'{glossed_pre(parts.with_, "run arm with", glosses)}</div>'
        f'{conclusion}<p class="muted">Recorded by <code>{esc(p["example"]["run"])}</code></p>'
        f'{render_why_prompt(p["predict"])}</div>'
    )


def render_flow(flow):
    items = "".join(f"<li>{esc(stage['label'])}</li>" for stage in flow)
    return block("Flow", f"<ol>{items}</ol>")


def render_confused(entries, written):
    items = []
    for entry in entries:
        other = esc(entry["id"])
        name = f'<a href="#u-{other}">{other}</a>' if entry["id"] in written else f"<code>{other}</code>"
        items.append(f"<li>{name}: {esc(entry['difference'])}</li>")
    return block("Confused with", "<ul>" + "".join(items) + "</ul>") if items else ""


def render_origin(origin):
    label = f"Origin: {origin['title']}, {origin['authors']}, {origin['year']}"
    return f'<p><a href="{esc(origin["url"])}">{esc(label)}</a></p>'


def render_references(refs):
    items = "".join(f'<li><a href="{esc(r["url"])}">{esc(r["title"])}</a></li>' for r in refs)
    return block("References", f"<ul>{items}</ul>") if items else ""


def render_chapters(chapters):
    names = {"1": "1st ed.", "2": "2nd ed."}
    lines = [f"Book chapter: {names.get(e, e + 'th ed.')} ch. " + ", ".join(str(n) for n in nums) for e, nums in chapters.items()]
    return "".join(f"<p>{esc(line)}</p>" for line in lines)


def render_question(q):
    mark = level_mark(q["level"]) if q.get("level") in (1, 2, 3) else ""
    return f'<div class="question">{mark}<p class="q-text">{esc(q["question"])}</p>{render_options(q, "options")}</div>'


def render_quiz(questions):
    return '<div class="practice">' + "".join(render_question(q) for q in questions) + "</div>"


def render_pitch(pitch):
    items = "".join(f"<li>{esc(r)}</li>" for r in pitch["rubric"])
    return (
        f'<p class="pitch-prompt">{esc(pitch["prompt"])}</p>'
        f'<details class="rubric-details"><summary>Show the checklist</summary><ul class="rubric">{items}</ul></details>'
    )


def step(pid, number, body):
    name = STEPS[number - 1]
    return (
        f'<section class="step" id="u-{pid}-s{number}" data-step="{number}" aria-labelledby="u-{pid}-s{number}-h">'
        f'<h3 id="u-{pid}-s{number}-h"><span class="num">{number}</span> {name}</h3>{body}</section>'
    )


def render_rail(pid, title):
    items = "".join(
        f'<li><a href="#u-{pid}-s{n}" data-step="{n}">{STEPS[n - 1]}</a></li>' for n in range(1, len(STEPS) + 1)
    )
    return f'<nav class="rail" aria-label="Steps in {esc(title)}"><ol>{items}</ol><p class="rail-note"></p></nav>'


def unit_steps(p, written, gloss=None, report=None, traces=None):
    pid = esc(p["id"])
    parts = arms(p)
    explain = (
        render_pitch(p["pitch"])
        + block("Sources", render_origin(p["origin"]) + render_chapters(visible_chapters(p)))
        + render_references(visible_references(p))
    )
    return [
        render_setup(parts) + f'<p class="predict-q">{esc(p["predict"]["question"])}</p>'
        + f'<div class="predict" data-pattern="{pid}">{render_options(p["predict"], "options predict-options")}</div>',
        render_run_tabs(pid, render_reveal(p, parts, p["example"].get("glosses"))),
        text_block("Problem", p["problem"], gloss) + render_flow(p["flow"]) + render_trace(p, traces),
        render_compare(report, p.get("compare_why")) + text_block("Use when", p["use_when"], gloss) + text_block("Not for", p["not_for"], gloss)
        + text_block("Cost", p["cost"], gloss) + text_block("Breaks when", p["breaks_when"], gloss)
        + render_confused(p.get("confused_with", []), written),
        f'<div class="practise" data-pattern="{pid}">{render_quiz(p["checks"])}</div>',
        explain,
    ]


def render_unit(p, written, glossary=None, report=None, traces=None):
    pid = esc(p["id"])
    aliases = ", ".join(p.get("aliases", []))
    gloss = Glossifier(glossary or {}, p.get("terms", []))
    # Three foldable layers, each glossing its own first use of a term: the main text, Basics, then Deep dive.
    summary = gloss.render(p["summary"])
    steps = "".join(step(pid, n, body) for n, body in enumerate(unit_steps(p, written, gloss, report, traces), start=1))
    gloss.new_layer()
    basics = render_basics(p, gloss)
    gloss.new_layer()
    deep = render_deep_dive(p, gloss)
    return (
        f'<section class="unit" id="u-{pid}" data-scope="u-{pid}" data-pattern="{pid}" aria-labelledby="u-{pid}-h">'
        '<div class="unit-main">'
        f'<header class="unit-head"><h2 class="unit-title" id="u-{pid}-h">{esc(p["title"])}</h2>{render_strip(p["lanes"])}</header>'
        + (f'<p class="aliases">Also called: {esc(aliases)}</p>' if aliases else "")
        + f'<div class="unit-summary prose">{summary}</div>{basics}{steps}{deep}'
        + '<p class="live" role="status" aria-live="polite"></p></div>'
        + render_rail(pid, p["title"]) + "</section>"
    )


def slim_unit(p):
    """What page code on the index reads of a pattern: the card, the search and the review deck. No run, trace, sweep or pitch."""
    return {
        "id": p["id"], "title": p["title"], "aliases": p.get("aliases", []), "canonical": p.get("canonical", ""),
        "summary": p["summary"], "problem": p["problem"], "use_when": p["use_when"], "path": p["path"], "level": p.get("level", 2),
        "lanes": [lane["name"] for lane in p["lanes"]], "checks": p["checks"], "predict": {"question": p["predict"]["question"]},
    }


def full_unit(p, report, traces):
    parts = arms(p)
    sweep = report.get("sweep") if usable(report) else None
    return {
        **slim_unit(p), "predict": p["predict"], "pitch": p["pitch"],
        "run": {"command": p["example"]["run"], "setup": parts.setup, "without": parts.without, "with": parts.with_,
                "conclusion": parts.conclusion},
        **({"sweep": sweep} if sweep else {}),
        **({"trace": trace} if (trace := traces_payload(p, traces)) else {}),
    }


def script_data(patterns, results=None, planned=None, traces=None, notes=None, slim=False):
    """The facts scripts need, as JSON for an inert script element; every `<` is escaped so no text can end the element.
    `slim` (the index) carries only what the cards, search and review read; a pattern page carries its full unit."""
    units = [slim_unit(p) if slim else full_unit(p, (results or {}).get(p["id"]), traces) for p in patterns]
    return json.dumps({"units": units, "planned": planned or [], "notes": notes or []}, sort_keys=True).replace("<", "\\u003c")
