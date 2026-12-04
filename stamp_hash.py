"""Hashes that a review stamp pins: the chapter mapping with its book reference, and the pattern's prose."""
import hashlib
import json

PROSE_FIELDS = (
    "summary", "problem", "use_when", "not_for", "cost", "breaks_when",
    "flow", "confused_with", "checks", "pitch",
)


def _digest(value):
    text = json.dumps(value, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def chapter_hash(pattern, edition):
    """sha256 over the chapters of one edition and every book reference."""
    books = [r for r in pattern.get("references", []) if r.get("kind") == "book"]
    return _digest({"chapters": pattern.get("chapters", {}).get(edition), "book": books})


def prose_hash(pattern):
    """sha256 over the prose fields; an edit to any of them voids a stamp."""
    return _digest({name: pattern.get(name) for name in PROSE_FIELDS})
