"""Builds the static site: `python3.12 build.py` writes docs/, `--check` reports files that are stale."""
import re
import sys
from pathlib import Path, PurePosixPath
from typing import Protocol

from notes import load_notes_safe
from render_notes import notes_payload, render_notes
from catalogue import load_catalogue, load_glossary, load_paths, load_patterns, load_results
from checks.tree import DiskTree
from render import esc, known_ids, render_hero, render_map, render_unit, script_data
from render_compare import render_measured
from render_levels import render_glossary
from render_pages import render_pattern_page
from trace_view import load_traces
from render_paths import planned_entries, render_coverage, render_paths, render_start_link

SITE_TITLE = "Data-system design patterns"
DISCLAIMER = "Independent of the authors and O'Reilly; no book text is reproduced here."
DOCS = "docs"
COPIED = {"style.css": "src/style.css"}
# Pure modules, each wrapped as window.<Name>; then the page code, which uses them. One classic script: file:// pages
# cannot import modules. Order matters: later files use earlier ones.
LIBRARIES = (("quiz", "Quiz"), ("persist", "Persist"), ("review", "Review"), ("search", "Search"), ("explain", "Explain"),
             ("predict", "Predict"), ("learn", "Learn"), ("sweep", "Sweep"), ("player", "Player"), ("hero", "Hero"))
PAGE_CODE = ("dom", "store", "predict_view", "cards_view", "progress_view", "level_view", "sweep_view", "player_view", "hero_view", "app")
PLACEHOLDER = re.compile(r"\{\{(title|hero|map|count|units|measured|measured_link|glossary|glossary_link|notes|notes_link|paths|paths_link|coverage|coverage_link|start_link|data|footer|level_control)\}\}")
IGNORED_NAMES = {".DS_Store"}


def strip_comment_lines(source):
    """Drop the lines that are only a // comment holding `://`: the copied modules' comments name file:// pages, and the
    site check refuses that token in shipped code. Every other comment stays, so no code line is ever touched."""
    kept = [
        line for line in source.splitlines(keepends=True)
        if not (line.lstrip().startswith("//") and "://" in line)
    ]
    return "".join(kept)


EXPORTED = re.compile(r"^export (?:function|const) (\w+)", re.M)
ANY_EXPORT = re.compile(r"^[ \t]*export\b", re.M)
ANY_IMPORT = re.compile(r"^[ \t]*import\b(?!\s*\()", re.M)


def classic_script(source, global_name):
    """Turn an ES module into a classic script exposing window.<global_name>; module imports do not load from file://.

    Only `export function` and `export const` are understood; any other export form, or an import, fails the build
    rather than ship a script that does not parse."""
    names = EXPORTED.findall(source)
    if len(ANY_EXPORT.findall(source)) != len(names):
        raise ValueError(f"{global_name}: only 'export function' and 'export const' are supported")
    if ANY_IMPORT.search(source):
        raise ValueError(f"{global_name}: a module cannot import another; pass what it needs in")
    body = re.sub(r"^export ", "", source, flags=re.M)
    return "(function () {\n" + body + "\nwindow." + global_name + " = { " + ", ".join(names) + " };\n})();\n"


def render_footer():
    return f'<footer class="foot" id="disclaimer"><p>{esc(DISCLAIMER)} Source on GitHub</p></footer>'


def render_page(template, patterns, glossary, results=None, plan=None, traces=None, notes=None, level_control=""):
    """The index page. `plan` is (paths, catalogue) from paths.json and catalogue.json; empty without them."""
    written = known_ids(patterns)
    paths, catalogue = plan or ([], [])
    paths_band = render_paths(paths, catalogue, patterns)
    coverage_band = render_coverage(paths, catalogue, patterns)
    results = results or {}
    measured = render_measured(patterns, results)
    notes_band = render_notes(notes or [], written)
    values = {
        "title": esc(SITE_TITLE),
        "hero": render_hero(patterns, traces),
        "map": render_map(patterns),
        "count": str(len(patterns)),
        "units": "".join(render_unit(p, written, glossary, results.get(p["id"]), traces) for p in patterns),
        "measured": measured,
        "measured_link": '<a href="#measured">Measured</a>' if measured else "",
        "notes": notes_band,
        "notes_link": '<a href="#notes">Notes</a>' if notes_band else "",
        "glossary": render_glossary(glossary, written),
        "glossary_link": '<a href="#glossary">Glossary</a>' if glossary else "",
        "paths": paths_band,
        "paths_link": '<a href="#paths">Paths</a>' if paths_band else "",
        "coverage": coverage_band,
        "coverage_link": '<a href="#coverage">Coverage</a>' if coverage_band else "",
        "start_link": render_start_link(paths, catalogue, patterns),
        "data": script_data(patterns, results, planned_entries(paths, catalogue, patterns), traces, notes_payload(notes or [])),
        "footer": render_footer(),
        "level_control": level_control,
    }
    return PLACEHOLDER.sub(lambda m: values[m.group(1)], template)


def read_text(tree, path):
    return tree.read_bytes(path).decode("utf-8")


def bundle(tree):
    """The one classic script: the wrapped libraries, then the page code."""
    libraries = [classic_script(read_text(tree, f"src/{name}.js"), glob) for name, glob in LIBRARIES]
    return strip_comment_lines("".join(libraries + [read_text(tree, f"src/{name}.js") for name in PAGE_CODE]))


def build_files(tree):
    """{path relative to docs/: file text} for the whole site."""
    patterns, results = load_patterns(tree), load_results(tree)
    plan = (load_paths(tree), load_catalogue(tree))
    glossary, traces = load_glossary(tree), load_traces(tree)
    level_control = read_text(tree, "src/level_control.html")
    page = render_page(read_text(tree, "src/page.html"), patterns, glossary, results, plan, traces, load_notes_safe(tree), level_control)
    files = {"index.html": page, ".nojekyll": "", "app.js": bundle(tree)}
    written = known_ids(patterns)
    site = {"title": SITE_TITLE, "level_control": level_control, "footer": render_footer()}
    template = read_text(tree, "src/pattern.html")
    files.update({f"p/{p['id']}.html": render_pattern_page(template, p, written, site, glossary, results.get(p["id"]), traces) for p in patterns})
    files.update({name: read_text(tree, src) for name, src in COPIED.items()})
    return files


def stale_files(want, have):
    """[(kind, path)] where kind is missing, differs or extra; sorted by path. `want` maps to text, `have` to bytes."""
    found = [("missing", p) for p in want if p not in have]
    found += [("differs", p) for p in want if p in have and have[p] != want[p].encode("utf-8")]
    found += [("extra", p) for p in have if p not in want]
    return sorted(found, key=lambda item: item[1])


class DocsStore(Protocol):
    def existing(self) -> dict[str, bytes]: ...

    def write(self, path: str, text: str) -> None: ...

    def remove(self, path: str) -> None: ...


def is_ignored(path):
    """True for a file the site ignores, by basename (editor and OS litter)."""
    return PurePosixPath(path).name in IGNORED_NAMES


class DiskDocs:
    """docs/ on disk; files named in IGNORED_NAMES are not part of it."""

    def __init__(self, root):
        self.root = Path(root)
        self.folder = self.root / DOCS

    def existing(self):
        if not self.folder.is_dir():
            return {}
        found = {f.relative_to(self.folder).as_posix(): f for f in sorted(self.folder.rglob("*")) if f.is_file()}
        return {p: f.read_bytes() for p, f in found.items() if not is_ignored(p)}

    def write(self, path, text):
        target = self.folder / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text, encoding="utf-8")

    def remove(self, path):
        target = self.folder / path
        target.unlink()
        for parent in target.parents:
            if parent == self.folder or any(parent.iterdir()):
                break
            parent.rmdir()


def write_site(want, store: DocsStore):
    """Make the store hold exactly `want`; returns a line per file written or removed."""
    lines = []
    for kind, path in stale_files(want, store.existing()):
        if kind == "extra":
            store.remove(path)
            lines.append(f"removed docs/{path}")
        else:
            store.write(path, want[path])
            lines.append(f"wrote docs/{path}")
    return lines


def run(argv, tree, store: DocsStore, out=sys.stdout):
    """Exit status: 0 on success; with --check, 1 when docs/ differs from the build."""
    want = build_files(tree)
    if "--check" in argv:
        stale = stale_files(want, store.existing())
        for kind, path in stale:
            print(f"docs/{path}: {kind}", file=out)
        return 1 if stale else 0
    for line in write_site(want, store):
        print(line, file=out)
    return 0


def main():
    root = Path(__file__).resolve().parent
    return run(sys.argv[1:], DiskTree(root), DiskDocs(root))


if __name__ == "__main__":
    sys.exit(main())
