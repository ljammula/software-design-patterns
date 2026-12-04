"""What the site may show of each pattern: the patterns sorted by title, and which book facts are stamped."""
import json
import re

from checks.patterns import load_patterns as load_pattern_files
from stamp_hash import chapter_hash

EDITION_IN_TITLE = re.compile(r"\b([12])(?:st|nd) ed\.")


def load_patterns(tree):
    """Every parsed patterns/<id>/pattern.json in the tree, sorted by title (then id)."""
    parsed = [data for _, data, _, _ in load_pattern_files(tree) if isinstance(data, dict)]
    return sorted(parsed, key=lambda p: (str(p.get("title", "")), str(p.get("id", ""))))


def load_glossary(tree):
    """glossary.json as {term: entry}; empty when the file is missing or not an object (the patterns check reports it)."""
    if "glossary.json" not in tree.paths():
        return {}
    try:
        data = json.loads(tree.read_bytes("glossary.json").decode("utf-8"))
    except (ValueError, UnicodeDecodeError):
        return {}
    return {t: e for t, e in data.items() if isinstance(e, dict) and isinstance(e.get("see"), list) and isinstance(e.get("definition"), str)} if isinstance(data, dict) else {}


def references_of(pattern):
    """The reference objects of a pattern; anything malformed is left out."""
    refs = pattern.get("references")
    return [r for r in refs if isinstance(r, dict)] if isinstance(refs, list) else []


def hashable(pattern):
    """True when chapters and references have the shapes stamp_hash reads."""
    refs = pattern.get("references", [])
    return isinstance(pattern.get("chapters", {}), dict) and isinstance(refs, list) and all(isinstance(r, dict) for r in refs)


def is_chapter_list(value):
    return isinstance(value, list) and all(isinstance(n, int) and not isinstance(n, bool) for n in value)


def stamped_editions(pattern):
    """Editions whose chapter_checked entry pins the current chapter mapping and book references."""
    if not hashable(pattern):
        return set()
    stamps = pattern.get("chapter_checked")
    stamps = stamps if isinstance(stamps, list) else []
    return {
        str(s["edition"])
        for s in stamps
        if isinstance(s, dict) and s.get("hash") == chapter_hash(pattern, str(s.get("edition")))
    }


def book_edition(reference):
    """'1' or '2' from the edition named in a book reference's title, else None."""
    m = EDITION_IN_TITLE.search(str(reference.get("title", "")))
    return m.group(1) if m else None


def visible_references(pattern):
    """All non-book references, plus a book reference whose edition is stamped."""
    stamped = stamped_editions(pattern)
    return [r for r in references_of(pattern) if r.get("kind") != "book" or book_edition(r) in stamped]


def visible_chapters(pattern):
    """{edition: [chapter, ...]} for stamped editions only."""
    stamped = stamped_editions(pattern)
    chapters = pattern.get("chapters")
    chapters = chapters if isinstance(chapters, dict) else {}
    return {e: chapters[e] for e in sorted(chapters) if e in stamped and is_chapter_list(chapters[e])}


def load_results(tree):
    """{pattern id: parsed results.json} for every pattern whose results file parses to an object; the comparisons
    check reports a file that does not."""
    found = {}
    for path in tree.paths():
        parts = path.split("/")
        if len(parts) != 3 or parts[0] != "patterns" or parts[2] != "results.json":
            continue
        try:
            data = json.loads(tree.read_bytes(path).decode("utf-8"))
        except (ValueError, UnicodeDecodeError):
            continue
        if isinstance(data, dict):
            found[parts[1]] = data
    return found


def load_list(tree, name, key):
    """The objects under `key` in a root JSON file; empty when the file is missing or malformed (checks/catalogue.py
    reports that)."""
    if name not in tree.paths():
        return []
    try:
        data = json.loads(tree.read_bytes(name).decode("utf-8"))
    except (ValueError, UnicodeDecodeError):
        return []
    items = data.get(key) if isinstance(data, dict) else None
    return [i for i in items if isinstance(i, dict)] if isinstance(items, list) else []


def load_paths(tree):
    """paths.json: the learning paths, each with its pattern ids in learning order."""
    return load_list(tree, "paths.json", "paths")


def load_catalogue(tree):
    """catalogue.json: one row per planned pattern id, written or not."""
    return load_list(tree, "catalogue.json", "patterns")
