"""HTML for the Paths band, the Coverage band and the top-bar start link, from paths.json, catalogue.json and the
written patterns. Static markup; it reads in full without scripts."""
import math

from render import esc
from render_levels import level_mark

WORDS_PER_MINUTE = 200
MINUTES_PER_STEP = 2
STEP_COUNT = 6
PROSE_FIELDS = ("summary", "problem", "use_when", "not_for", "cost", "breaks_when", "plain", "everyday")


def minutes(pattern):
    """Reading time of a written pattern in whole minutes: its prose at 200 words a minute, rounded up, plus 2 minutes
    for each of the six steps (predict, run, why, compare, practise, explain back)."""
    words = sum(len(str(pattern.get(f, "")).split()) for f in PROSE_FIELDS)
    for point in pattern.get("deep_dive") or []:
        words += len(str(point.get("point", "")).split()) + len(str(point.get("why", "")).split())
    return math.ceil(words / WORDS_PER_MINUTE) + MINUTES_PER_STEP * STEP_COUNT


def level_of(row):
    return row["level"] if row.get("level") in (1, 2, 3) else 2


def path_item(row, written):
    """One pattern in a path: a link and its reading time when written, greyed with the word planned when not."""
    mark = level_mark(level_of(row))
    pid = esc(row["id"])
    if row["id"] in written:
        return (f'<li class="path-item written" data-id="{pid}"><a href="#u-{pid}">{esc(row["title"])}</a> {mark} '
                f'<span class="path-time">about {minutes(written[row["id"]])} minutes</span> '
                f'<a class="page-link" href="p/{pid}.html">own page</a></li>')
    return (f'<li class="path-item planned" data-id="{pid}"><span class="path-title">{esc(row["title"])}</span> {mark} '
            '<span class="path-status">planned</span></li>')


def render_path(path, rows, written):
    items = "".join(path_item(rows[pid], written) for pid in path["patterns"] if pid in rows)
    done = sum(1 for pid in path["patterns"] if pid in written)
    return (f'<article class="path" id="path-{esc(path["id"])}" aria-labelledby="path-{esc(path["id"])}-h">'
            f'<h3 id="path-{esc(path["id"])}-h">{esc(path["title"])}</h3><p>{esc(path["summary"])}</p>'
            f'<p class="path-count muted">{done} of {len(path["patterns"])} written</p><ol class="path-list">{items}</ol></article>')


def usable(paths, catalogue):
    return bool(paths) and bool(catalogue) and all(isinstance(p.get("patterns"), list) for p in paths)


def render_paths(paths, catalogue, patterns):
    """The Paths band: one card per path, its patterns in learning order."""
    if not usable(paths, catalogue):
        return ""
    rows = {r["id"]: r for r in catalogue}
    written = {p["id"]: p for p in patterns}
    cards = "".join(render_path(p, rows, written) for p in paths)
    return (f'<section class="band" id="paths" aria-labelledby="paths-h"><h2 id="paths-h">Paths</h2>'
            f'<p class="muted">Each path lists patterns in the order to learn them: the gentlest first.</p>'
            f'<div class="paths">{cards}</div></section>')


def origin_text(row):
    origin = row.get("origin") or {}
    note = "" if row.get("origin_checked") is not False else " (not yet checked)"
    return f'{origin.get("title", "")}, {origin.get("year", "")}{note}'


def coverage_row(row, written):
    pid = esc(row["id"])
    title = f'<a href="#u-{pid}">{esc(row["title"])}</a>' if row["id"] in written else esc(row["title"])
    status = "written" if row["id"] in written else "planned"
    return (f'<tr class="{status}"><th scope="row">{title}</th><td>{level_mark(level_of(row))}</td>'
            f'<td>{status}</td><td>{esc(origin_text(row))}</td></tr>')


def coverage_group(path, rows, written):
    body = "".join(coverage_row(rows[pid], written) for pid in path["patterns"] if pid in rows)
    return (f'<tbody><tr class="group"><th colspan="4" scope="colgroup">{esc(path["title"])}</th></tr>{body}</tbody>')


def render_coverage(paths, catalogue, patterns):
    """The Coverage band: how many of the planned patterns are written, and a table grouped by path."""
    if not usable(paths, catalogue):
        return ""
    rows = {r["id"]: r for r in catalogue}
    written = {p["id"] for p in patterns}
    done = sum(1 for r in catalogue if r["id"] in written)
    total = len(catalogue)
    line = f"{done} of {total} written"
    pct = round(100 * done / total)
    groups = "".join(coverage_group(p, rows, written) for p in paths)
    return (
        f'<section class="band" id="coverage" aria-labelledby="coverage-h"><h2 id="coverage-h">Coverage</h2>'
        f'<p class="coverage-line">{esc(line)}</p>'
        f'<span class="bar" role="img" aria-label="{esc(line)}"><span class="bar-fill" style="--pct:{pct}"></span></span>'
        '<div class="table-scroll"><table class="cmp-table coverage-table"><caption>Every planned pattern, by path, with the '
        'earliest public source it is drawn from</caption><thead><tr><th scope="col">Pattern</th><th scope="col">Level</th>'
        f'<th scope="col">Status</th><th scope="col">Origin</th></tr></thead>{groups}</table></div></section>'
    )


def start_target(paths, catalogue, patterns):
    """Id of the first level 1 written pattern of the first path that has one, else None."""
    rows = {r["id"]: r for r in catalogue}
    written = {p["id"] for p in patterns}
    for path in paths:
        for pid in path.get("patterns", []):
            if pid in written and rows.get(pid, {}).get("level") == 1:
                return pid
    return None


def render_start_link(paths, catalogue, patterns):
    if not usable(paths, catalogue):
        return ""
    pid = start_target(paths, catalogue, patterns)
    target = f"#u-{esc(pid)}" if pid else "#paths"  # no level 1 pattern is written yet: open the Paths band instead
    return f'<a class="start-link" href="{target}">New here? Start with the path</a>'


def planned_entries(paths, catalogue, patterns):
    """[{id, title, path}] of the planned rows, for the search index."""
    written = {p["id"] for p in patterns}
    return [{"id": r["id"], "title": r["title"], "path": r.get("path", "")} for r in catalogue if r["id"] not in written]
