"""One page per written pattern: the pattern's whole interactive lesson, so a single pattern can be shared as a URL."""
import re

from render import esc, render_unit, script_data

UNIT_LINK = re.compile(r'href="#u-([a-z0-9_]+)(-s[0-9]+)?"')
PLACEHOLDER = re.compile(r"\{\{(page_title|description|site_title|level_control|unit|data|footer)\}\}")
ALL_PATTERNS = "../index.html#map"


def relink_units(html, own=None, folder=""):
    """Links to a pattern's unit (`#u-<id>`, or a step `#u-<id>-s<n>`) become links to that pattern's page under `folder`
    (`p/` from the index, empty from a pattern page); a link to the page's own unit, `own`, stays an in-page anchor."""
    def page(m):
        if m.group(1) == own:
            return m.group(0)
        return f'href="{folder}{m.group(1)}.html{"#u-" + m.group(1) + m.group(2) if m.group(2) else ""}"'
    return UNIT_LINK.sub(page, html)


def neighbours(pid, paths, written):
    """(previous id, next id) of a pattern among the written patterns of its own path; None where there is none."""
    for path in paths:
        members = [i for i in path.get("patterns", []) if i in written]
        if pid in members:
            at = members.index(pid)
            return (members[at - 1] if at else None), (members[at + 1] if at + 1 < len(members) else None)
    return None, None


def render_path_nav(pid, paths, written, titles):
    """Previous and next pattern of this pattern's path; the last pattern (or one in no path) links back to the catalogue."""
    before, after = neighbours(pid, paths, written)
    prev_link = f'<a class="prev" href="{esc(before)}.html">← {esc(titles[before])}</a>' if before else ""
    if after:
        next_link = f'<a class="next" href="{esc(after)}.html">{esc(titles[after])} →</a>'
    else:
        next_link = f'<a class="next" href="{ALL_PATTERNS}">All patterns</a>'
    return f'<nav class="path-nav" aria-label="In this path">{prev_link}{next_link}</nav>'


def render_pattern_page(template, p, written, site, glossary=None, report=None, traces=None, paths=()):
    """The complete HTML document for one written pattern. `site` holds the shared pieces: title, level_control, footer,
    and `titles` ({id: title} of every written pattern, for the previous and next links)."""
    pid = p["id"]
    unit = relink_units(render_unit(p, written, glossary, report, traces), pid)
    nav = render_path_nav(pid, paths, written, site.get("titles", {}))
    values = {
        "page_title": esc(f'{p["title"]} - {site["title"]}'),
        # The predict question, not the summary: format_lint holds a quoted span (an attribute value too) to 15 words.
        "description": esc(p["predict"]["question"]),
        "site_title": esc(site["title"]),
        "level_control": site["level_control"],
        "unit": unit + nav,
        "data": script_data([p], {pid: report} if report else {}, [], traces, []),
        "footer": site["footer"],
    }
    return PLACEHOLDER.sub(lambda m: values[m.group(1)], template)
