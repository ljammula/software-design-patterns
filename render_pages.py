"""One page per written pattern: the pattern's whole interactive lesson, so a single pattern can be shared as a URL."""
import re

from render import esc, render_unit, script_data

UNIT_LINK = re.compile(r'href="#u-([a-z0-9_]+)"')
PLACEHOLDER = re.compile(r"\{\{(page_title|description|site_title|level_control|unit|data|footer)\}\}")


def relink_units(unit_html, pid):
    """Links to another pattern's unit become links to that pattern's page; a link to this unit's own anchor stays."""
    return UNIT_LINK.sub(lambda m: m.group(0) if m.group(1) == pid else f'href="{m.group(1)}.html"', unit_html)


def render_pattern_page(template, p, written, site, glossary=None, report=None, traces=None):
    """The complete HTML document for one written pattern. `site` holds the shared pieces: title, level_control, footer."""
    pid = p["id"]
    unit = relink_units(render_unit(p, written, glossary, report, traces), pid)
    values = {
        "page_title": esc(f'{p["title"]} - {site["title"]}'),
        # The predict question, not the summary: format_lint holds a quoted span (an attribute value too) to 15 words.
        "description": esc(p["predict"]["question"]),
        "site_title": esc(site["title"]),
        "level_control": site["level_control"],
        "unit": unit,
        "data": script_data([p], {pid: report} if report else {}, [], traces, []),
        "footer": site["footer"],
    }
    return PLACEHOLDER.sub(lambda m: values[m.group(1)], template)
