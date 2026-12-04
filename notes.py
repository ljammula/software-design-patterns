"""Load notes/<id>.md lessons: a small front matter, plain text blocks, and optional quiz cards in <id>.checks.json.

The format is the agentic-engineering hub's. One addition: `unverified: <ref title>` (repeatable) marks a citation
whose source nobody has checked yet; the page prints "[unverified]" beside it until the line is removed."""
import datetime
import json
import re

from checks.tree import DiskTree

NOTE_PATH = re.compile(r"notes/([a-z0-9][a-z0-9-]*)\.md")
KEYS = {"title", "date", "related", "ref", "unverified"}


class NoteError(ValueError):
    """A note file the site cannot use; the message names the file."""


def _split(text):
    """(front-matter lines, body lines); ValueError when the --- block is missing or unclosed."""
    lines = text.splitlines()
    if not lines or lines[0].strip() != "---":
        raise ValueError("must start with a --- front matter line")
    for i in range(1, len(lines)):
        if lines[i].strip() == "---":
            return lines[1:i], lines[i + 1:]
    raise ValueError("front matter is not closed by a second --- line")


def _front(lines):
    """{key: [values]} from `key: value` lines; unknown keys and lines without a colon are errors."""
    out = {}
    for line in lines:
        if not line.strip():
            continue
        key, sep, value = line.partition(":")
        key = key.strip()
        if not sep or key not in KEYS:
            raise ValueError(f"unknown front matter line {line!r}")
        out.setdefault(key, []).append(value.strip())
    return out


def _single(front, key):
    values = front.get(key, [])
    if len(values) != 1 or not values[0]:
        raise ValueError(f"{key} is required exactly once and must not be empty")
    return values[0]


def _date(text):
    if not re.fullmatch(r"\d{4}-\d{2}-\d{2}", text):
        raise ValueError(f"date {text!r} is not a valid YYYY-MM-DD date")
    try:
        datetime.date.fromisoformat(text)
    except ValueError:
        raise ValueError(f"date {text!r} is not a valid YYYY-MM-DD date") from None
    return text


def _ref(text):
    title, sep, url = (part.strip() for part in text.partition("|"))
    if not sep or not title:
        raise ValueError(f"ref {text!r} must be '<title> | <https url>'")
    if not url.startswith("https://") or " " in url:
        raise ValueError(f"ref url {url!r} must start with https://")
    return {"title": title, "url": url}


def _related(front):
    ids = [i.strip() for v in front.get("related", []) for i in v.split(",") if i.strip()]
    return list(dict.fromkeys(ids))


def _unverified(front, refs):
    titles = [r["title"] for r in refs]
    unknown = [t for t in front.get("unverified", []) if t not in titles]
    if unknown:
        raise ValueError(f"unverified {unknown[0]!r} is not the title of a ref")
    return [t for t in titles if t in front.get("unverified", [])]


def _blocks(lines):
    """Paragraphs split on blank lines; a run of `- ` lines is a bullet list; the rest is plain text."""
    blocks, para, items = [], [], []

    def flush():
        if para:
            blocks.append({"kind": "p", "text": " ".join(para)})
        if items:
            blocks.append({"kind": "ul", "items": list(items)})
        para.clear()
        items.clear()

    for line in lines:
        text = line.strip()
        if not text:
            flush()
        elif text.startswith("- "):
            if para:
                flush()
            items.append(text[2:].strip())
        else:
            if items:
                flush()
            para.append(text)
    flush()
    return blocks


def _checks(text):
    if text is None:
        return []
    try:
        data = json.loads(text)
    except ValueError as err:
        raise ValueError(f"checks file is not valid JSON ({err})") from None
    if not isinstance(data, list) or not all(isinstance(c, dict) for c in data):
        raise ValueError("checks file must be a JSON list of checks")
    return data


def parse_note(note_id, text, checks_text=None):
    """One note dict; NoteError naming the file for any problem."""
    try:
        front_lines, body = _split(text)
        front = _front(front_lines)
        refs = [_ref(r) for r in front.get("ref", [])]
        return {
            "id": note_id,
            "title": _single(front, "title"),
            "date": _date(_single(front, "date")),
            "related": _related(front),
            "refs": refs,
            "unverified": _unverified(front, refs),
            "blocks": _blocks(body),
            "checks": _checks(checks_text),
        }
    except ValueError as err:
        raise NoteError(f"notes/{note_id}.md: {err}") from None


def note_ids(tree):
    return sorted(m.group(1) for p in tree.paths() if (m := NOTE_PATH.fullmatch(p)))


def load_one(tree, nid):
    """The parsed note notes/<nid>.md with its checks file when there is one."""
    extra = f"notes/{nid}.checks.json"
    checks = tree.read_bytes(extra).decode("utf-8") if extra in tree.paths() else None
    return parse_note(nid, tree.read_bytes(f"notes/{nid}.md").decode("utf-8"), checks)


def load_notes(tree):
    """Every note, newest date first, then id. Raises NoteError on the first bad file."""
    notes = [load_one(tree, nid) for nid in note_ids(tree)]
    return sorted(notes, key=lambda n: (-datetime.date.fromisoformat(n["date"]).toordinal(), n["id"]))


def load_notes_safe(tree):
    """load_notes, or [] when a file is bad (the notes check reports that, so a build can still say why elsewhere)."""
    try:
        return load_notes(tree)
    except NoteError:
        return []
