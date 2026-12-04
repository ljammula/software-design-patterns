"""Disclaimer: the front door and every generated page say, visibly, that the repo is independent of the book's
authors and publisher. README: a line outside code fences starting with the text. Site pages (`docs/**/*.html`):
an element with id="disclaimer", with no hidden ancestor, whose text (whitespace collapsed, typographic
apostrophes folded) contains it."""
import html
import re
from html.parser import HTMLParser
from pathlib import PurePosixPath

from checks.tree import DiskTree

DISCLAIMER = "Independent of the authors and O'Reilly"
README = "README.md"
SITE_DIR = "docs/"
SITE_INDEX = "docs/index.html"
HTML_SUFFIXES = {".html", ".htm"}
INVISIBLE_TAGS = {"script", "style", "template", "title", "noscript"}
VOID_TAGS = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr"}
WHITESPACE = re.compile(r"\s+")
DISPLAY_NONE = re.compile(r"display\s*:\s*none")


def fold(text):
    """Collapse whitespace (including no-break spaces) and fold typographic apostrophes."""
    return WHITESPACE.sub(" ", text.replace("’", "'")).strip()


def hides(tag, attrs):
    return (
        tag in INVISIBLE_TAGS
        or "hidden" in attrs
        or attrs.get("aria-hidden") == "true"
        or bool(DISPLAY_NONE.search(attrs.get("style") or ""))
    )


class _DisclaimerText(HTMLParser):
    """Collects text inside every visible element with id="disclaimer", using a stack of open elements."""

    def __init__(self):
        super().__init__()  # convert_charrefs=True: handle_data receives unescaped text
        self.stack = []  # (tag, hidden, capturing)
        self.parts = []

    def _top(self):
        return self.stack[-1] if self.stack else ("", False, False)

    def handle_starttag(self, tag, attrs):
        if tag in VOID_TAGS:
            return
        attrs = dict(attrs)
        _, hidden, capturing = self._top()
        hidden = hidden or hides(tag, attrs)
        capturing = capturing or (attrs.get("id") == "disclaimer" and not hidden)
        self.stack.append((tag, hidden, capturing and not hidden))

    def handle_endtag(self, tag):
        for i in range(len(self.stack) - 1, -1, -1):
            if self.stack[i][0] == tag:
                del self.stack[i:]
                return

    def handle_data(self, data):
        if self._top()[2]:
            self.parts.append(data)


def html_has_disclaimer(text):
    parser = _DisclaimerText()
    parser.feed(text)
    parser.close()
    return DISCLAIMER in fold(" ".join(parser.parts))


def readme_has_disclaimer(text):
    in_fence = False
    for line in text.lstrip("﻿").splitlines():
        if line.lstrip().startswith("```"):
            in_fence = not in_fence
        elif not in_fence and fold(html.unescape(line)).startswith(DISCLAIMER):
            return True
    return False


def site_pages(paths):
    return [p for p in paths if p.startswith(SITE_DIR) and PurePosixPath(p).suffix.lower() in HTML_SUFFIXES]


def _decode(tree, path):
    try:
        return tree.read_bytes(path).decode("utf-8"), None
    except UnicodeDecodeError:
        return None, f"{path}: not valid UTF-8, disclaimer not checked"


def _required(paths):
    """README always; docs/index.html once a docs/ tree exists."""
    needed = [README] + ([SITE_INDEX] if any(p.startswith(SITE_DIR) for p in paths) else [])
    return [f"{p} is missing" for p in needed if p not in paths]


def check(tree):
    paths = tree.paths()
    problems = _required(paths)
    for path in ([README] if README in paths else []) + site_pages(paths):
        text, problem = _decode(tree, path)
        ok = text is not None and (html_has_disclaimer(text) if path != README else readme_has_disclaimer(text))
        if problem or not ok:
            problems.append(problem or f"{path}: no visible line with {DISCLAIMER!r}")
    return problems


def run(root, env, tree=None):
    return check(tree or DiskTree(root))
