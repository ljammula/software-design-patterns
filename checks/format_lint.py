"""Format lint: keeps book-style wording and assets out of the tree. It cannot detect copying."""
import json
import re
from pathlib import PurePosixPath

from checks.tree import DiskTree

PROSE_DIRS = ("patterns", "notes", "docs")
PROSE_FILES = ("README.md",)
SKIPPED_PARTS = {".git", "__pycache__"}
IMAGE_SUFFIXES = {".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg"}
ALLOWED_IMAGES = {"src/og.png", "docs/og.png"}
MAX_QUOTED_WORDS = 15

NUMBERING = re.compile(r"\b(Figure|Table|Example) \d+-\d+")
CURLY_QUOTE = re.compile("“([^”]*)”")
STRAIGHT_QUOTE = re.compile(r'"([^"\n]*)"')
BOOK_TITLE = "Designing Data-Intensive Applications"
BOOK_CITATION = re.compile(
    r"^Designing Data-Intensive Applications, (1st ed\., ch\. ([1-9]|1[0-2])|2nd ed\., ch\. ([1-9]|1[0-4])): \S.*$"
)


def _text(tree, path):
    try:
        return tree.read_bytes(path).decode("utf-8")
    except UnicodeDecodeError:
        return ""


def _tree_paths(tree):
    return [p for p in tree.paths() if not SKIPPED_PARTS.intersection(PurePosixPath(p).parts)]


def prose_paths(tree):
    """Paths under patterns/, notes/, docs/ plus README.md."""
    return [p for p in _tree_paths(tree) if PurePosixPath(p).parts[0] in PROSE_DIRS or p in PROSE_FILES]


def check_numbering(tree):
    """A token of the book's numbering style (Figure, Table or Example, digits, hyphen, digits)."""
    problems = []
    for path in prose_paths(tree):
        for n, line in enumerate(_text(tree, path).splitlines(), 1):
            if NUMBERING.search(line):
                problems.append(f"{path}:{n}: book-style numbering token")
    return problems


def _long_spans(text):
    """(offset, word count) of each quoted span over the limit."""
    return [
        (m.start(), len(m.group(1).split()))
        for pattern in (CURLY_QUOTE, STRAIGHT_QUOTE)
        for m in pattern.finditer(text)
        if len(m.group(1).split()) > MAX_QUOTED_WORDS
    ]


def _json_strings(value):
    if isinstance(value, str):
        yield value
    elif isinstance(value, list):
        for item in value:
            yield from _json_strings(item)
    elif isinstance(value, dict):
        for item in value.values():
            yield from _json_strings(item)


JSON_BLOCK = re.compile(r'(<script type="application/json"[^>]*>)(.*?)(</script>)', re.S)


def _string_span_problems(path, text):
    """Spans inside each string value of a JSON text (the value's own quotes are not a span); None if it is not JSON."""
    try:
        strings = list(_json_strings(json.loads(text)))
    except ValueError:
        return None
    return [
        f"{path}: quoted span of {words} words inside a string value (limit {MAX_QUOTED_WORDS})"
        for s in strings
        for _, words in _long_spans(s)
    ]


def _text_span_problems(path, text):
    return [
        f"{path}:{text.count(chr(10), 0, start) + 1}: quoted span of {words} words (limit {MAX_QUOTED_WORDS})"
        for start, words in _long_spans(text)
    ]


def _quoted_span_problems(path, text):
    """JSON: spans inside each string value. HTML: its JSON data blocks the same way, the rest as text."""
    if path.endswith(".json"):
        found = _string_span_problems(path, text)
        if found is not None:
            return found
    if path.endswith(".html"):
        problems = []
        for _, body, _ in JSON_BLOCK.findall(text):
            problems += _string_span_problems(path, body) or []
        return problems + _text_span_problems(path, JSON_BLOCK.sub(lambda m: m.group(1) + m.group(3), text))
    return _text_span_problems(path, text)


def check_quoted_spans(tree):
    return [p for path in prose_paths(tree) for p in _quoted_span_problems(path, _text(tree, path))]


def check_blockquotes(tree):
    problems = []
    for path in _tree_paths(tree):
        parts = PurePosixPath(path).parts
        if len(parts) == 2 and parts[0] == "notes" and path.endswith(".md"):
            for n, line in enumerate(_text(tree, path).splitlines(), 1):
                if line.startswith(">"):
                    problems.append(f"{path}:{n}: blockquote in notes")
    return problems


def check_images(tree):
    return [
        f"{p}: image file not allowed"
        for p in _tree_paths(tree)
        if PurePosixPath(p).suffix.lower() in IMAGE_SUFFIXES and p not in ALLOWED_IMAGES
    ]


def _book_titles(text):
    """Titles of the book references in one pattern.json; unparseable JSON yields none."""
    try:
        data = json.loads(text)
    except ValueError:
        return []
    refs = data.get("references", []) if isinstance(data, dict) else []
    return [
        str(r.get("title", ""))
        for r in refs
        if isinstance(r, dict) and r.get("kind") == "book" and str(r.get("title", "")).startswith(BOOK_TITLE)
    ]


def _is_pattern_json(path):
    parts = PurePosixPath(path).parts
    return len(parts) == 3 and parts[0] == "patterns" and parts[2] == "pattern.json"


def check_book_citations(tree):
    problems = []
    for path in filter(_is_pattern_json, _tree_paths(tree)):
        text = _text(tree, path)
        lines = text.splitlines()
        for title in _book_titles(text):
            if not BOOK_CITATION.fullmatch(title):
                line = next((i for i, ln in enumerate(lines, 1) if title in ln), 1)
                problems.append(f"{path}:{line}: book citation not in the fixed form: {title}")
    return problems


def check_encoding(tree):
    """A prose file that is not UTF-8 cannot be linted; say so instead of treating it as empty."""
    bad = []
    for path in prose_paths(tree):
        try:
            tree.read_bytes(path).decode("utf-8")
        except UnicodeDecodeError:
            bad.append(f"{path}: not valid UTF-8, not checked")
    return bad


def run(root, env, tree=None):
    tree = tree or DiskTree(root)
    return [
        p
        for check in (check_encoding, check_numbering, check_quoted_spans, check_blockquotes, check_images, check_book_citations)
        for p in check(tree)
    ]
