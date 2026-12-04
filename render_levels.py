"""HTML for the reader levels: the Basics and Deep dive blocks, glossary popovers and band, level marks, recorded-run
glosses and the run tabs. Static markup that reads in full without scripts; `src/level_view.js` folds and tabs it."""
import html
import re
from collections import Counter

from checks.levels import term_regex, term_source

LEVEL_WORDS = {1: "Basics", 2: "Standard", 3: "Deep"}
DOTS = {1: "●○○", 2: "●●○", 3: "●●●"}
SOURCE_URL = "https://github.com/ljammula/software-design-patterns"
GO_DOWNLOAD = "https://go.dev/dl/"


def esc(value):
    return html.escape(str(value))


def slug(term):
    return term.replace(" ", "-")


class Glossifier:
    """Wraps the first use of each of a unit's glossary terms, per layer, in a no-script popover (a details element)."""

    def __init__(self, glossary, terms):
        self.defs = {t: glossary[t]["definition"] for t in terms if t in glossary}
        self.seen = set()
        names = sorted(self.defs, key=len, reverse=True)
        words = "|".join(term_source(n) for n in names)
        self.pattern = re.compile(r"\b(?:" + words + r")\b", re.I) if names else None

    def new_layer(self):
        """Start a foldable layer: each term is wrapped again at its first use there, so a reader who opens only one
        layer still meets the popover."""
        self.seen = set()

    def key_of(self, matched):
        """The term a matched word belongs to; the longest term wins ('commitment' over 'commit')."""
        return next(t for t in sorted(self.defs, key=len, reverse=True) if term_regex(t).fullmatch(matched))

    def popover(self, matched, key):
        return (f'<dfn class="term"><details class="gloss"><summary>{esc(matched)}</summary>'
                f'<span class="gloss-def">{esc(self.defs[key])}</span></details></dfn>')

    def render(self, text):
        if self.pattern is None:
            return esc(text)
        out, pos = [], 0
        for m in self.pattern.finditer(text):
            key = self.key_of(m.group(0))
            if key in self.seen:
                continue
            self.seen.add(key)
            out += [esc(text[pos:m.start()]), self.popover(m.group(0), key)]
            pos = m.end()
        return "".join(out) + esc(text[pos:])


def level_mark(level):
    return (f'<span class="level-mark" data-level="{level}"><span aria-hidden="true">{DOTS[level]}</span> '
            f'{LEVEL_WORDS[level]}</span>')


def learn_first(requires, titles):
    if not requires:
        return ""
    names = ", ".join(esc(titles.get(r, r)) for r in requires)
    return f'<span class="card-first">Learn first: {names}</span>'


def lanes_picture(lanes):
    """The parts of the example as a labelled row of boxes: 'writer, reader, three copies'."""
    boxes = "".join(f'<li><span class="lane-name">{esc(l["name"])}</span><span class="lane-kind">{esc(l["kind"])}</span></li>'
                    for l in lanes)
    kinds = Counter(l["kind"] for l in lanes)
    caption = "The parts of this example: " + ", ".join(f"{n} {k}{'s' if n > 1 else ''}" for k, n in sorted(kinds.items())) + "."
    return f'<figure class="lanes-fig"><ul class="lanes-row">{boxes}</ul><figcaption>{esc(caption)}</figcaption></figure>'


def layer(css, heading, body, is_open=True):
    """A foldable layer. Open in the static page, so it reads in full without scripts."""
    state = " open" if is_open else ""
    return f'<details class="layer {css}"{state}><summary><h3 class="layer-h">{esc(heading)}</h3></summary>{body}</details>'


def render_basics(p, gloss):
    if not p.get("plain"):
        return ""
    body = (f'<div class="prose plain">{gloss.render(p["plain"])}</div>'
            f'<div class="prose everyday"><strong>In everyday terms.</strong> {gloss.render(p.get("everyday", ""))}</div>'
            + lanes_picture(p["lanes"]))
    return layer("basics-layer", "Basics", body)


def source_link(pid):
    return f'<p><a href="{SOURCE_URL}/blob/main/patterns/{esc(pid)}/example.go">Read the Go source of this example</a></p>'


def render_deep_dive(p, gloss):
    points = p.get("deep_dive")
    if not points:
        return ""
    items = "".join(f'<li><strong>{gloss.render(d["point"])}</strong><div class="prose">{gloss.render(d["why"])}</div></li>'
                    for d in points)
    return layer("deep-layer", "Deep dive", source_link(p["id"]) + f"<ul>{items}</ul>")


def glossed_lines(text, glosses):
    return [(line.strip(), glosses[line.strip()]) for line in text.splitlines() if line.strip() in glosses]


def render_glosses(text, glosses):
    """What each recorded line means, folded under the output; empty when no line of `text` has a gloss."""
    found = glossed_lines(text, glosses or {})
    if not found:
        return ""
    items = "".join(f"<li><code>{esc(line)}</code> {esc(gloss)}</li>" for line, gloss in found)
    return f'<details class="glosses"><summary>What each line means</summary><ul>{items}</ul></details>'


def run_yourself(pid):
    command = f"go run ./patterns/{pid}"
    clone = f"git clone {SOURCE_URL}\ncd software-design-patterns"
    return (
        f'<ol class="run-steps"><li>Install <a href="{GO_DOWNLOAD}">Go 1.26</a> or newer.</li>'
        f'<li>Get the code:<pre class="cmd" tabindex="0"><code>{esc(clone)}</code></pre></li>'
        f'<li>Run this pattern:<pre class="cmd" tabindex="0"><code>{esc(command)}</code></pre></li></ol>'
        '<p class="muted">It prints the same text as the recorded run, every time.</p>'
    )


def render_run_tabs(pid, recorded):
    return (
        f'<div class="run-tabs" data-pattern="{esc(pid)}">'
        f'<section class="run-panel" data-panel="recorded"><h4 class="panel-h">See the recorded run</h4>{recorded}</section>'
        f'<section class="run-panel" data-panel="yourself"><h4 class="panel-h">Run it yourself</h4>{run_yourself(pid)}</section>'
        "</div>"
    )


def render_glossary(glossary, written):
    """The Glossary band: every term A-Z, with links to the units that use it."""
    if not glossary:
        return ""
    rows = []
    for term in sorted(glossary):
        entry = glossary[term]
        links = ", ".join(f'<a href="#u-{esc(s)}">{esc(s)}</a>' for s in entry["see"] if s in written)
        see = f' <span class="see">See: {links}</span>' if links else ""
        rows.append(f'<dt id="g-{esc(slug(term))}">{esc(term)}</dt><dd>{esc(entry["definition"])}{see}</dd>')
    return (f'<section class="band" id="glossary" aria-labelledby="glossary-h"><h2 id="glossary-h">Glossary</h2>'
            f'<dl class="glossary">{"".join(rows)}</dl></section>')
