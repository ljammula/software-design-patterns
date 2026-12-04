"""The sequence diagram of a recorded run: static inline SVG, no script.

One column per lane, time downward by step order (the `at` milliseconds sit in a left gutter, so a short and a long
gap read the same). A message step (send, deliver, drop) is an arrow between two lanes; a fault is a shaded bar on the
lanes it touches; a crash, restart or mark is a small sign on its lane; each stage is a labelled band. Colours come
from the page's custom properties (see style.css), so one drawing serves both colour schemes. The root carries only a
`viewBox`, and no namespace URL: inline SVG in HTML does not need one, and the site check refuses any `://`."""
from html import escape

GUTTER = 58
COLUMN = 104
HEAD = 46
BODY_TOP = HEAD - 4  # the header SVG covers 0 to here; the body SVG starts here
ROW = 26
LABEL_LINE = 15
LABEL_PAD = 10
SIDE_PAD = 10
CHARS_PER_PIXEL = 1 / 6.3
MESSAGE_KINDS = ("send", "deliver", "drop")
WORDS = {"req": "request", "resp": "response", "ack": "acknowledgement"}


def step_kind(step):
    """The first word of the recorded name: send, deliver, drop, fault-start, fault-end, crash, restart, mark ..."""
    return step["name"].split(" ", 1)[0]


def step_detail(step):
    """What follows the kind: the message type, the fault kind or the stage tag; empty when nothing follows."""
    return step["name"].split(" ", 1)[1] if " " in step["name"] else ""


def message_words(detail):
    """'main.writeReq' as 'write request': the package dropped, camel case split, short forms spelled out."""
    name = detail.rsplit(".", 1)[-1]
    words, current = [], ""
    for ch in name:
        if ch.isupper() and current:
            words.append(current)
            current = ""
        current += ch.lower()
    words.append(current)
    return " ".join(WORDS.get(w, w) for w in words if w)


def wrap(text, width_px):
    """Lines of `text` that fit `width_px` at the label size."""
    limit = max(12, int(width_px * CHARS_PER_PIXEL))
    lines, line = [], ""
    for word in text.split():
        if line and len(line) + 1 + len(word) > limit:
            lines.append(line)
            line = word
        else:
            line = f"{line} {word}".strip()
    return lines + [line] if line else lines


def stage_of(trace):
    """{step number: stage index}; a step outside every stage is left out."""
    found = {}
    for index, stage in enumerate(trace["stages"]):
        for n in range(stage["first"], stage["last"] + 1):
            found[n] = index
    return found


def layout(trace, labels, width):
    """Top of each step's row and each stage's band: (rows {n: y}, bands [(index, top, bottom, lines)], bottom)."""
    owner = stage_of(trace)
    rows, bands, y, current = {}, [], HEAD, None
    for step in trace["steps"]:
        index = owner.get(step["n"])
        if index != current:
            current = index
            if index is not None:
                lines = wrap(labels[index], width - 2 * SIDE_PAD)
                bands.append([index, y, y, lines])
                y += LABEL_PAD + LABEL_LINE * len(lines)
        rows[step["n"]] = y
        y += ROW
        if bands and current is not None:
            bands[-1][2] = y
    return rows, [tuple(b) for b in bands], y


def lane_shape(kind, x, y):
    """A small mark for the lane's kind: client a circle, node a square, storage a can, anything else a diamond."""
    if kind == "client":
        return f'<circle class="shape" cx="{x}" cy="{y}" r="6"/>'
    if kind == "node":
        return f'<rect class="shape" x="{x - 6}" y="{y - 6}" width="12" height="12" rx="2"/>'
    if kind == "storage":
        # No spaces inside the path data: the format lint counts words between quotes.
        return (f'<path class="shape" d="M{x - 6},{y - 4}v8a6,2.5,0,0,0,12,0v-8a6,2.5,0,0,0-12,0a6,2.5,0,0,0,12,0"/>')
    return f'<path class="shape" d="M{x} {y - 7}l7 7l-7 7l-7 -7z"/>'


def lane_heads(lanes, xs):
    """The lane header: each lane's kind shape and name, in its own small SVG so the page can keep it in view."""
    parts = []
    for lane in lanes:
        x = xs[lane["name"]]
        parts.append(lane_shape(lane["kind"], x, 12))
        parts.append(f'<text class="lane-name" x="{x}" y="36" text-anchor="middle">{escape(lane["name"])}</text>')
    return "".join(parts)


def lifelines(lanes, xs, bottom):
    return "".join(
        f'<line class="life" x1="{xs[lane["name"]]}" y1="{BODY_TOP}" x2="{xs[lane["name"]]}" y2="{bottom}"/>' for lane in lanes
    )


def band_shapes(bands, width):
    """The shaded rows of the stages, drawn first so everything else sits on top."""
    return "".join(
        f'<rect class="band band-{"a" if index % 2 == 0 else "b"}" x="0" y="{top}" width="{width}" height="{bottom - top}"/>'
        for index, top, bottom, _ in bands
    )


def band_labels(bands):
    """Each stage's label on an opaque chip, drawn last so a fault span or an arrow never runs through the text."""
    parts = []
    for index, top, _, lines in bands:
        parity = "a" if index % 2 == 0 else "b"
        chip_width = int(max(len(line) for line in lines) * 6.6) + 8
        chip_height = LABEL_LINE * len(lines) + 4
        parts.append(f'<rect class="chip chip-{parity}" x="{SIDE_PAD - 4}" y="{top + LABEL_PAD - 4}" width="{chip_width}" height="{chip_height}" rx="3"/>')
        text = "".join(
            f'<tspan x="{SIDE_PAD}" y="{top + LABEL_PAD + LABEL_LINE * (i + 1) - 4}">{escape(line)}</tspan>'
            for i, line in enumerate(lines)
        )
        parts.append(f'<text class="band-label">{text}</text>')
    return "".join(parts)


def fault_spans(trace, rows, xs, bottom):
    """A shaded bar on each lane a fault touches, from its start step to its end step (or the end of the run)."""
    open_at, parts = {}, []

    def bar(start, stop, step):
        lanes = {step["lane"], step.get("to", step["lane"])}
        for lane in sorted(lanes & set(xs)):
            parts.append(
                f'<rect class="fault" x="{xs[lane] - 6}" y="{start}" width="12" height="{max(stop - start, 6)}"/>'
            )

    for step in trace["steps"]:
        kind = step_kind(step)
        key = (step_detail(step), step["lane"], step.get("to", ""))
        if kind == "fault-start":
            open_at[key] = (rows[step["n"]] + ROW / 2, step)
        elif kind == "fault-end" and key in open_at:
            start, first = open_at.pop(key)
            bar(start, rows[step["n"]] + ROW / 2, first)
    for start, first in open_at.values():
        bar(start, bottom, first)
    return "".join(parts)


def arrow_shape(kind, x1, x2, y):
    """The line (and head) of one message; a message to the same lane is a short stub."""
    if x1 == x2:
        x2 = x1 + 22
    direction = 1 if x2 > x1 else -1
    dash = " dashed" if kind == "drop" else ""
    line_end = x2 - 8 * direction if kind == "deliver" else x2
    parts = [f'<line class="shaft{dash}" x1="{x1}" y1="{y}" x2="{line_end}" y2="{y}"/>']
    if kind == "send":
        parts.append(f'<circle class="tail" cx="{x1}" cy="{y}" r="3"/>')
    if kind == "deliver":
        parts.append(f'<path class="head" d="M{x2} {y}l{-9 * direction} -4v8z"/>')
    if kind == "drop":
        parts.append(f'<path class="cross" d="M{x2 - 5},{y - 5}l10,10m0,-10l-10,10"/>')
    return "".join(parts)


def sign_shape(kind, x, y):
    """The sign of a step that has no arrow."""
    if kind == "mark":
        return f'<path class="mark" d="M{x},{y - 6}l6,6l-6,6l-6,-6z"/>'
    if kind == "crash":
        return f'<path class="cross" d="M{x - 6},{y - 6}l12,12m0,-12l-12,12"/>'
    if kind == "restart":
        return f'<path class="tick" d="M{x - 6},{y + 4}a6,6,0,1,1,3,3m-3,-6v4h4"/>'
    return f'<circle class="tail" cx="{x}" cy="{y}" r="3"/>'


def side_label(kind, step, x, y):
    """A short word beside a sign: the fault kind, 'crash' or 'restart'."""
    word = {"fault-start": step_detail(step), "crash": "crash", "restart": "restart"}.get(kind)
    return f'<text class="note" x="{x + 10}" y="{y + 4}">{escape(word)}</text>' if word else ""


def arrow_label(step, x1, x2, y):
    mid = (x1 + x2) / 2 if x1 != x2 else x1 + 11
    return f'<text class="note" x="{mid:.0f}" y="{y - 5}" text-anchor="middle">{escape(message_words(step_detail(step)))}</text>'


def step_group(prefix, step, y, xs, sentence, width):
    kind = step_kind(step)
    x1 = xs[step["lane"]]
    mid = y + ROW / 2
    body = f'<rect class="hl" x="0" y="{y}" width="{width}" height="{ROW}"/>'
    if kind in MESSAGE_KINDS:
        x2 = xs.get(step["to"], x1)
        body += arrow_shape(kind, x1, x2, mid) + arrow_label(step, x1, x2, mid)
    else:
        body += sign_shape(kind, x1, mid) + side_label(kind, step, x1, mid)
    return (f'<g class="st {kind}" id="{prefix}-s{step["n"]}" data-step="{step["n"]}">'
            f'<title>{escape(sentence)}</title>{body}</g>')


def gutter_times(trace, rows):
    """The `at` time in the left gutter, written where it changes."""
    parts, last = [], None
    for step in trace["steps"]:
        if step["at"] != last:
            parts.append(f'<text class="at" x="{GUTTER - 8}" y="{rows[step["n"]] + ROW / 2 + 4}" text-anchor="end">{step["at"]} ms</text>')
            last = step["at"]
    return "".join(parts)


def render_sequence(unit, scenario, trace, lanes, labels, sentences):
    """The SVGs of one recorded run: a small lane header, then the body. Both share one width and one set of columns.

    `labels` is the label of each stage (index-aligned with trace['stages']); `sentences` maps a step number to the
    sentence shown in its <title>. Step ids are `<unit>-<scenario>-s<n>`."""
    width = GUTTER + COLUMN * len(lanes)
    xs = {lane["name"]: GUTTER + COLUMN * i + COLUMN // 2 for i, lane in enumerate(lanes)}
    rows, bands, bottom = layout(trace, labels, width)
    prefix = f"{unit}-{scenario}"
    size = f'style="min-width:{width}px;max-width:{width * 3 // 2}px"'
    steps = "".join(step_group(prefix, s, rows[s["n"]], xs, sentences[s["n"]], width) for s in trace["steps"])
    head = (
        f'<svg class="seq-head" id="{prefix}-head" viewBox="0 0 {width} {BODY_TOP}" {size} aria-hidden="true">'
        + lane_heads(lanes, xs) + "</svg>"
    )
    body = (
        f'<svg class="seq seq-{scenario}" id="{prefix}-seq" viewBox="0 {BODY_TOP} {width} {bottom + 8 - BODY_TOP}" '
        f'role="group" aria-label="Sequence diagram of the {scenario} run" {size}>'
        + band_shapes(bands, width) + lifelines(lanes, xs, bottom) + fault_spans(trace, rows, xs, bottom)
        + gutter_times(trace, rows) + steps + band_labels(bands) + "</svg>"
    )
    return head + body
