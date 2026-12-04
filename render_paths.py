"""HTML for the intro (title, one sentence, start button) and the Coverage band, from paths.json, catalogue.json and the
written patterns. Static markup; it reads in full without scripts."""
from render import esc
from render_levels import level_mark


def level_of(row):
    return row["level"] if row.get("level") in (1, 2, 3) else 2


def usable(paths, catalogue):
    return bool(paths) and bool(catalogue) and all(isinstance(p.get("patterns"), list) for p in paths)


def origin_text(row):
    origin = row.get("origin") or {}
    note = "" if row.get("origin_checked") is not False else " (not yet checked)"
    return f'{origin.get("title", "")}, {origin.get("year", "")}{note}'


def coverage_row(row, written):
    pid = esc(row["id"])
    title = f'<a href="p/{pid}.html">{esc(row["title"])}</a>' if row["id"] in written else esc(row["title"])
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


INTRO_SENTENCE = "Each pattern asks you to predict what breaks, shows a recorded run with and without the pattern, then explains why."


def render_intro(site_title, paths, catalogue, patterns):
    """The top of the index: the site title, what a pattern page does, and a button to the first pattern to learn."""
    pid = start_target(paths, catalogue, patterns) if usable(paths, catalogue) else None
    titles = {p["id"]: p["title"] for p in patterns}
    if pid:
        button = f'<a class="start-button" href="p/{esc(pid)}.html">Start with {esc(titles[pid])}</a>'
    else:
        button = '<a class="start-button" href="#map">Browse the patterns</a>'  # no level 1 pattern is written yet
    return f'<section class="intro" id="intro"><h1>{esc(site_title)}</h1><p>{esc(INTRO_SENTENCE)}</p><p>{button}</p></section>'


def planned_entries(paths, catalogue, patterns):
    """[{id, title, path}] of the planned rows, for the search index."""
    written = {p["id"] for p in patterns}
    return [{"id": r["id"], "title": r["title"], "path": r.get("path", "")} for r in catalogue if r["id"] not in written]
