"""Overlap gate. Usage: overlap.py <book-text-file> [--stamp --source <label>] [root]

Reads a plain-text file that lives OUTSIDE this repo, and scans all the repo's prose for any run of 8 words it
shares with that text (case, punctuation, hyphenation and line wraps are normalised away on both sides). It prints
only `file:line <12 hex of sha256 of the shared run's first 8 words>` for each shared run, never the words, then a
count; exit 1 when there is any. A run that lies entirely inside one cited title or origin author list (pattern references and origin,
catalogue origin, note refs) is not a finding; it is counted on its own line. On a clean run, `--stamp` writes `overlap_checked {date, hash, source}` into every
written pattern, where hash is the pattern's prose hash."""
import datetime
import hashlib
import json
import re
import sys
import unicodedata
from html.parser import HTMLParser
from pathlib import Path

import stamp_hash
from checks.tree import DiskTree

SHINGLE = 8
FOLD = str.maketrans({
    "‘": "'", "’": "'", "‛": "'", "“": '"', "”": '"',
    "‐": "-", "‑": "-", "‒": "-", "–": "-", "—": "-", "―": "-", "−": "-",
})
WORD = re.compile(r"[^\W_]+")
HYPHEN_BREAK = re.compile(r"[^\W_]-\s*$")
GO_LEXEME = re.compile(r"//[^\n]*|/\*.*?\*/|\"(?:\\.|[^\"\\\n])*\"|`[^`]*`|'(?:\\.|[^'\\\n])+'", re.S)
GO_ESCAPE = re.compile(r"\\[ntr]")
JSON_PROSE_FILES = ("glossary.json",)
PROSE_FILES = ("README.md", "AGENTS.md")


class OverlapError(Exception):
    """The scan cannot run (bad book path, unreadable file); nothing was checked."""


def _clean(line):
    """One line folded and lowercased; apostrophes vanish so a contraction stays one word."""
    return unicodedata.normalize("NFKC", line).translate(FOLD).lower().replace("'", "")


def tokens(text):
    """[(word, line)] with lines counted from 1. A word split by a hyphen at a line end is joined and keeps the
    line it started on; every other hyphen and all punctuation separate words."""
    out = []
    join = False
    for number, raw in enumerate(text.splitlines(), 1):
        line = _clean(raw)
        words = WORD.findall(line)
        if join and words and line.lstrip()[:1].isalnum() and out:
            word, at = out[-1]
            out[-1] = (word + words[0], at)
            words = words[1:]
        out += [(w, number) for w in words]
        join = bool(HYPHEN_BREAK.search(line))
    return out


def runs_of(words, size=SHINGLE):
    """The size-word windows of a token list as [(first line, text)]."""
    return [(words[i][1], " ".join(w for w, _ in words[i:i + size])) for i in range(len(words) - size + 1)]


def _key(text):
    return hashlib.blake2b(text.encode("utf-8"), digest_size=8).digest()


def book_runs(book_text):
    """The set of keys of every 8-word run in the book text."""
    return {_key(text) for _, text in runs_of(tokens(book_text))}


def _exempt(key, exempt):
    """True when a shared run is a citation: exempt is True (the whole stream is one cited title) or a set of the
    keys of every 8-word run inside a cited title."""
    return exempt is True or (bool(exempt) and key in exempt)


def _shared(words, known, exempt=None):
    """([(line, 12 hex)], skipped): one finding per maximal stretch of consecutive shared runs, naming its first
    run; runs that lie entirely inside a cited title are not findings and are counted in skipped."""
    found, inside, skipped = [], False, 0
    for line, text in runs_of(words):
        key = _key(text)
        cited = key in known and _exempt(key, exempt)
        skipped += cited
        hit = key in known and not cited
        if hit and not inside:
            found.append((line, hashlib.sha256(text.encode("utf-8")).hexdigest()[:12]))
        inside = hit
    return found, skipped


def go_texts(source):
    """[(text, first line)] of the comments and string literals of Go source; adjacent // lines form one text."""
    out = []
    last_end = None
    for m in GO_LEXEME.finditer(source):
        line = source.count("\n", 0, m.start()) + 1
        text = GO_ESCAPE.sub(" ", m.group(0))
        if m.group(0).startswith("//") and out and last_end == line - 1 and out[-1][2]:
            out[-1] = (out[-1][0] + "\n" + text, out[-1][1], True)
        else:
            out.append((text, line, m.group(0).startswith("//")))
        last_end = line + m.group(0).count("\n")
    return [(text, line) for text, line, _ in out]


class _Visible(HTMLParser):
    """Visible text of an HTML page: [(text, line)] without script and style content."""

    def __init__(self):
        super().__init__()
        self.parts, self.skip = [], 0

    def handle_starttag(self, tag, attrs):
        self.skip += tag in ("script", "style")

    def handle_endtag(self, tag):
        self.skip -= tag in ("script", "style") and self.skip > 0

    def handle_data(self, data):
        if not self.skip:
            self.parts.append((data, self.getpos()[0]))


def html_words(source):
    """The page's visible text as one token stream, each word on the line of its text node."""
    parser = _Visible()
    parser.feed(source)
    return [(w, line + at - 1) for text, line in parser.parts for w, at in tokens(text)]


def json_strings(value):
    """Every string value in a parsed JSON document, in order."""
    if isinstance(value, str):
        yield value
    elif isinstance(value, list):
        for item in value:
            yield from json_strings(item)
    elif isinstance(value, dict):
        for item in value.values():
            yield from json_strings(item)


def _json_line(raw, text):
    """The line of the raw JSON where the string starts (best effort; 1 when not found)."""
    at = raw.find(json.dumps(text, ensure_ascii=False)[1:25])
    return raw.count("\n", 0, at) + 1 if at >= 0 else 1


def _decoded(tree, path):
    return tree.read_bytes(path).decode("utf-8", "replace")


def pattern_titles(data):
    """The cited titles of one parsed pattern.json: references[].title and origin.title."""
    refs = data.get("references") if isinstance(data, dict) else None
    origin = data.get("origin") if isinstance(data, dict) else None
    titles = [r.get("title") for r in refs if isinstance(r, dict)] if isinstance(refs, list) else []
    if isinstance(origin, dict):
        titles += [origin.get("title"), origin.get("authors")]  # an author list is citation metadata too
    return {t for t in titles if isinstance(t, str) and t.strip()}


def _json_streams(tree, path):
    """[(text, line, cited)]: each JSON string; cited when it is one of the file's own cited titles."""
    raw = _decoded(tree, path)
    try:
        data = json.loads(raw)
    except ValueError:
        return [(raw, 1, False)]
    titles = pattern_titles(data) if path.endswith("/pattern.json") else set()
    return [(s, _json_line(raw, s), s in titles) for s in json_strings(data)]


def note_streams(text):
    """[(text, line, cited)] for a note: each ref and unverified front matter line is a cited title on its own; the
    rest of the file keeps its line numbers with those lines blanked."""
    cited, rest = [], []
    for number, line in enumerate(text.splitlines(), 1):
        key, _, value = line.partition(":")
        if key.strip() in ("ref", "unverified") and number > 1:
            cited.append((value.partition("|")[0], number, True))
            rest.append("")
        else:
            rest.append(line)
    return [("\n".join(rest), 1, False)] + cited


def cited_titles(tree):
    """Every cited title in the repo: pattern references and origin, catalogue origin, note ref lines."""
    found = set()
    for path in tree.paths():
        if path.endswith("/pattern.json") and path.startswith("patterns/"):
            found |= _titles_of(tree, path, pattern_titles)
        elif path == "catalogue.json":
            found |= _titles_of(tree, path, catalogue_titles)
        elif path.startswith("notes/") and path.endswith(".md"):
            found |= {t.strip() for t, _, _ in note_streams(_decoded(tree, path))[1:]}
    return {t for t in found if t}


def catalogue_titles(data):
    rows = data.get("patterns") if isinstance(data, dict) else None
    origins = [r.get("origin") for r in rows if isinstance(r, dict)] if isinstance(rows, list) else []
    fields = [o.get(k) for o in origins if isinstance(o, dict) for k in ("title", "authors")]
    return {f for f in fields if isinstance(f, str) and f.strip()}


def _titles_of(tree, path, extract):
    try:
        return extract(json.loads(_decoded(tree, path)))
    except ValueError:
        return set()


def citation_runs(titles):
    """The keys of every 8-word run that lies inside one cited title."""
    return {_key(text) for t in titles for _, text in runs_of(tokens(t))}


def _prose_texts(tree, path, parts):
    """[(text, line, cited)] for a non-HTML prose file, or None when the file is not prose."""
    if path.endswith(".json") and (path in JSON_PROSE_FILES or path.endswith("/pattern.json") and parts[0] == "patterns"):
        return _json_streams(tree, path)
    if path.endswith(".go") and parts[0] in ("patterns", "sim"):
        return [(t, line, False) for t, line in go_texts(_decoded(tree, path))]
    if parts[0] == "notes" and path.endswith(".md"):
        return note_streams(_decoded(tree, path))
    if path in PROSE_FILES:
        return [(_decoded(tree, path), 1, False)]
    return None


def streams(tree, cite_keys=frozenset()):
    """[(path, token list, exempt)] for every prose source in the tree; each JSON string and Go literal stands alone.
    exempt is True for a cited title, the set of cited-title run keys for a rendered page, else None."""
    out = []
    for path in tree.paths():
        parts = path.split("/")
        if path.endswith(".html") and parts[0] == "docs":
            out.append((path, html_words(_decoded(tree, path)), cite_keys))
            continue
        texts = _prose_texts(tree, path, parts)
        out += [(path, [(w, line + at - 1) for w, at in tokens(text)], True if cited else None)
                for text, line, cited in texts or []]
    return out


def scan(tree, known):
    """(['path:line hash'], skipped): each shared run found in the tree's prose, and the number of shared runs
    skipped because they lie inside a cited title."""
    found, skipped = [], 0
    for path, words, exempt in streams(tree, citation_runs(cited_titles(tree))):
        hits, n = _shared(words, known, exempt)
        found += [f"{path}:{line} {digest}" for line, digest in hits]
        skipped += n
    return found, skipped


def read_book(path, root):
    """The text of the book file; refused when it lies inside the repo, so no book text can enter a commit."""
    book, root = Path(path).resolve(), Path(root).resolve()
    if book == root or root in book.parents:
        raise OverlapError("the book text must live outside the repo")
    try:
        return book.read_text(encoding="utf-8", errors="replace")
    except OSError as e:
        raise OverlapError(f"cannot read the book text: {e.strerror}") from e


def stamp_patterns(root, source, today):
    """Write overlap_checked into every patterns/<id>/pattern.json; returns the ids stamped."""
    done = []
    for path in sorted((Path(root) / "patterns").glob("*/pattern.json")):
        pattern = json.loads(path.read_text(encoding="utf-8"))
        pattern["overlap_checked"] = {"date": today, "hash": stamp_hash.prose_hash(pattern), "source": source}
        path.write_text(json.dumps(pattern, indent=1, ensure_ascii=False) + "\n", encoding="utf-8")
        done.append(path.parent.name)
    return done


def parse_args(argv):
    """(book path, stamp flag, source label, root); ValueError (one line) for a bad call."""
    args, flags = [a for a in argv[1:] if not a.startswith("--")], [a for a in argv[1:] if a.startswith("--")]
    source = None
    if "--source" in argv:
        i = argv.index("--source")
        source = argv[i + 1] if i + 1 < len(argv) else None
        args = [a for a in args if a != source]
    if not args or len(args) > 2 or set(flags) - {"--stamp", "--source"}:
        raise ValueError(__doc__.splitlines()[0])
    if "--stamp" in flags and not (source and source.strip()):
        raise ValueError("--stamp needs --source <label> naming where the book text came from")
    root = Path(args[1]) if len(args) == 2 else Path(__file__).resolve().parent
    return args[0], "--stamp" in flags, source, root


def main(argv, today=None):
    try:
        book, stamp, source, root = parse_args(argv)
        found, skipped = scan(DiskTree(root), book_runs(read_book(book, root)))
    except (ValueError, OverlapError) as e:
        print(f"overlap: {e}", file=sys.stderr)
        return 2
    for line in found:
        print(line)
    print(f"{len(found)} shared run(s) of {SHINGLE} words")
    print(f"{skipped} shared run(s) skipped as inside a cited title")
    if found or not stamp:
        return 1 if found else 0
    ids = stamp_patterns(root, source, today or datetime.date.today().isoformat())
    print(f"overlap_checked written into {len(ids)} pattern(s)")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
