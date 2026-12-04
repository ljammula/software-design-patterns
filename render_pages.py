"""One static page per written pattern, with no script, so a single pattern can be shared as a URL."""
from catalogue import visible_chapters, visible_references
from render import arms, block, esc, render_chapters, render_flow, render_origin, render_references, render_reveal, render_setup, text_block
from render_compare import render_compare

PAGE_SUFFIX = "Data-system design patterns"


def head(p):
    title = esc(f'{p["title"]} - {PAGE_SUFFIX}')
    # The predict question, not the summary: format_lint holds a quoted span (an attribute value too) to 15 words.
    summary = esc(p["predict"]["question"])
    return (
        '<!doctype html>\n<html lang="en">\n<head>\n<meta charset="utf-8">\n'
        '<meta name="viewport" content="width=device-width, initial-scale=1">\n<meta name="color-scheme" content="light dark">\n'
        f'<title>{title}</title>\n<meta name="description" content="{summary}">\n'
        '<meta property="og:type" content="website">\n'
        f'<meta property="og:title" content="{title}">\n<meta property="og:description" content="{summary}">\n'
        '<meta name="twitter:card" content="summary">\n'
        f'<meta name="twitter:title" content="{title}">\n<meta name="twitter:description" content="{summary}">\n'
        '<link rel="stylesheet" href="../style.css">\n</head>\n'
    )


def render_confused(entries, written):
    """Links to the other patterns' own pages when they are written; plain ids otherwise."""
    items = []
    for entry in entries:
        other = esc(entry["id"])
        name = f'<a href="{other}.html">{other}</a>' if entry["id"] in written else f"<code>{other}</code>"
        items.append(f"<li>{name}: {esc(entry['difference'])}</li>")
    return block("Confused with", "<ul>" + "".join(items) + "</ul>") if items else ""


def render_pattern_page(p, written, footer, report=None):
    """The complete HTML document for one written pattern."""
    parts = arms(p)
    pid = esc(p["id"])
    sources = block("Sources", render_origin(p["origin"]) + render_chapters(visible_chapters(p)))
    body = (
        f'<p><a class="back" href="../index.html#u-{pid}">Open this pattern in the full site: questions, review and progress</a></p>'
        f'<h1>{esc(p["title"])}</h1><p class="unit-summary">{esc(p["summary"])}</p>'
        + (text_block("In plain words", p["plain"]) if p.get("plain") else "")
        + text_block("Problem", p["problem"])
        + block("The example", render_setup(parts) + render_reveal(p, parts, p["example"].get("glosses")))
        + render_compare(report, p.get("compare_why"))
        + text_block("Use when", p["use_when"]) + text_block("Not for", p["not_for"]) + text_block("Cost", p["cost"])
        + render_flow(p["flow"]) + render_confused(p.get("confused_with", []), written)
        + sources + render_references(visible_references(p))
    )
    return f'{head(p)}<body class="pattern-page">\n<main class="page">{body}</main>\n{footer}\n</body>\n</html>\n'
