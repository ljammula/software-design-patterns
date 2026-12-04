"""Site: docs/ equals a fresh build, loads nothing from the network, and every in-page link resolves.

The external rule fails closed. In HTML and SVG every attribute value holding `://` or starting `//` is a
problem, except `href` on an `<a>`. Script and style code (`.js`, `.css`, inline) may not hold a network
URL or an API that opens one. Any other text file may not hold `://`."""
import re
from html.parser import HTMLParser
from pathlib import PurePosixPath

from build import build_files, is_ignored, stale_files
from checks.tree import DiskTree

SITE_DIR = "docs/"
MARKUP_SUFFIXES = {".html", ".htm", ".svg"}
CODE_SUFFIXES = {".js", ".mjs", ".css"}
CODE_TOKENS = {
    "://": re.compile(r"://"),
    "url(//": re.compile(r"url\(\s*['\"]?//", re.I),
    "@import": re.compile(r"@import", re.I),
    "fetch(": re.compile(r"\bfetch\s*\("),
    "XMLHttpRequest": re.compile(r"XMLHttpRequest"),
    "WebSocket": re.compile(r"WebSocket"),
    "EventSource": re.compile(r"EventSource"),
    "sendBeacon": re.compile(r"sendBeacon"),
    "import(": re.compile(r"\bimport\s*\("),
}
REFRESH_URL = re.compile(r"url\s*=\s*['\"]?([^'\";\s]+)", re.I)
CODE_TAGS = {"script", "style"}


def remote_value(value):
    return "://" in value or value.startswith("//") or bool(CODE_TOKENS["url(//"].search(value))


class _Page(HTMLParser):
    """Collects ids, in-page links, remote attribute values and the bodies of inline script and style."""

    def __init__(self):
        super().__init__()
        self.ids, self.hrefs, self.remote, self.code = set(), [], [], []
        self._open = None

    def handle_starttag(self, tag, attrs):
        attrs = [(k, (v or "").strip()) for k, v in attrs]
        named = dict(attrs)
        if named.get("id"):
            self.ids.add(named["id"])
        if tag == "a" and named.get("href", "").startswith("#"):
            self.hrefs.append(named["href"][1:])
        self.remote += [f'<{tag} {k}="{v}">' for k, v in attrs if remote_value(v) and not (tag == "a" and k == "href")]
        if tag == "meta" and named.get("http-equiv", "").lower() == "refresh":
            m = REFRESH_URL.search(named.get("content", ""))
            if m and remote_value(m.group(1)) and not remote_value(named["content"]):
                self.remote.append(f'<meta content="{named["content"]}">')
        self._open = tag if tag in CODE_TAGS else None

    def handle_endtag(self, tag):
        self._open = None

    def handle_data(self, data):
        if self._open:
            self.code.append(data)


def parse(text):
    page = _Page()
    page.feed(text)
    page.close()
    return page


def site_bytes(tree):
    """{path under docs/: bytes} for the files the tree holds there, ignored names left out."""
    return {
        p[len(SITE_DIR):]: tree.read_bytes(p)
        for p in tree.paths() if p.startswith(SITE_DIR) and not is_ignored(p)
    }


def split_text(raw):
    """({path: text} for the decodable files, [path of each undecodable file])."""
    texts, binary = {}, []
    for path, data in raw.items():
        try:
            texts[path] = data.decode("utf-8")
        except UnicodeDecodeError:
            binary.append(path)
    return texts, sorted(binary)


def stale_problems(tree, raw, binary):
    """The stale-build line; a file already reported as not text is not named again."""
    try:
        want = build_files(tree)
    except Exception as e:  # a tree that cannot be rendered is a finding, not a crash
        return [f"build: cannot render ({type(e).__name__}: {e})"]
    stale = [(kind, path) for kind, path in stale_files(want, raw) if path not in binary]
    names = ", ".join(f"{path} ({kind})" for kind, path in stale)
    return [f"build: docs/ is stale ({names})"] if stale else []


def code_tokens(text):
    return [name for name, pattern in CODE_TOKENS.items() if pattern.search(text)]


def external_in(path, text):
    """What a file holds that could reach the network, as short descriptions."""
    suffix = PurePosixPath(path).suffix.lower()
    if suffix in MARKUP_SUFFIXES:
        page = parse(text)
        return page.remote + [t for chunk in page.code for t in code_tokens(chunk)]
    if suffix in CODE_SUFFIXES:
        return code_tokens(text)
    return ["://"] if "://" in text else []


def external_problems(texts):
    return [f"external: docs/{path}: {what}" for path, text in sorted(texts.items()) for what in external_in(path, text)]


def anchor_problems(texts):
    problems = []
    for path, text in sorted(texts.items()):
        if PurePosixPath(path).suffix.lower() not in {".html", ".htm"}:
            continue
        page = parse(text)
        problems += [f"anchors: #{h} in docs/{path}" for h in page.hrefs if h and h not in page.ids]
    return problems


def check(tree):
    raw = site_bytes(tree)
    texts, binary = split_text(raw)
    problems = stale_problems(tree, raw, binary)
    problems += [f"build: docs/{path} is not text" for path in binary]
    return problems + external_problems(texts) + anchor_problems(texts)


def run(root, env, tree=None):
    return check(tree or DiskTree(root))
