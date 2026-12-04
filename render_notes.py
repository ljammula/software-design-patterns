"""The Notes band: short lessons from notes/<id>.md, newest first, as static HTML that reads without scripts."""
import html

UNVERIFIED = "[unverified]"


def esc(value):
    return html.escape(str(value))


def render_block(block):
    if block["kind"] == "ul":
        return "<ul>" + "".join(f"<li>{esc(i)}</li>" for i in block["items"]) + "</ul>"
    return f'<p>{esc(block["text"])}</p>'


def render_ref(ref, unverified):
    mark = f' <span class="unverified">{UNVERIFIED}</span>' if ref["title"] in unverified else ""
    return f'<li><a href="{esc(ref["url"])}" rel="noopener">{esc(ref["title"])}</a>{mark}</li>'


def render_note(note, written):
    related = [f'<a href="#u-{esc(i)}">{esc(i)}</a>' for i in note["related"] if i in written]
    links = f'<p class="note-links">Related: {" ".join(related)}</p>' if related else ""
    refs = "".join(render_ref(r, note["unverified"]) for r in note["refs"])
    sources = f'<h4>Sources</h4><ul class="note-refs">{refs}</ul>' if refs else ""
    return (
        f'<article class="lesson" id="n-{esc(note["id"])}">'
        f'<h3>{esc(note["title"])}</h3><p class="muted">{esc(note["date"])}</p>'
        + "".join(render_block(b) for b in note["blocks"]) + links + sources + "</article>"
    )


def render_notes(notes, written):
    """The band, or "" when there are no notes."""
    if not notes:
        return ""
    return (
        '<section class="band" id="notes" aria-labelledby="notes-h"><h2 id="notes-h">Notes</h2>'
        f'<p class="muted">{len(notes)} short lessons, newest first. Each lists its sources.</p>'
        '<div class="notes">' + "".join(render_note(n, written) for n in notes) + "</div></section>"
    )


def notes_payload(notes):
    """What scripts need: each note that has quiz cards, with its title (the review links back to it)."""
    return [{"id": n["id"], "title": n["title"], "checks": n["checks"]} for n in notes if n["checks"]]
