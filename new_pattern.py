#!/usr/bin/env python3
"""Start a new pattern: `python3.12 new_pattern.py <id>` (make new P=<id>) copies templates/pattern/ to patterns/<id>/
and flips the planned row for <id> in catalogue.json to written. The skeleton fails `make verify` until every field,
the example, the comparison and the traces are filled in and the pattern is reviewed."""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent
ID_PATTERN = re.compile(r"[a-z][a-z0-9_]*")
TEMPLATE_SUFFIX = ".tmpl"


class NewPatternError(ValueError):
    """The id cannot be used for a new pattern."""


def flip_to_written(root, pid):
    """Set the planned row of <id> in catalogue.json to written; the row must exist and be planned. Returns the row
    as it was, so the new pattern.json can start from the title, path, level and origin already decided."""
    path = Path(root) / "catalogue.json"
    catalogue = json.loads(path.read_text(encoding="utf-8"))
    row = next((r for r in catalogue["patterns"] if r.get("id") == pid), None)
    if row is None:
        raise NewPatternError(f"{pid!r} has no row in catalogue.json; add it as planned (and to paths.json) first")
    if row.get("status") != "planned":
        raise NewPatternError(f"{pid!r} is not planned in catalogue.json")
    planned = json.loads(json.dumps(row))
    row["status"] = "written"
    row.pop("origin_checked", None)
    path.write_text(json.dumps(catalogue, indent=1, ensure_ascii=False) + "\n", encoding="utf-8")
    return planned


def prefill(text, row):
    """pattern.json text with the catalogue row's title, path, level and origin (title, authors, year) filled in."""
    pattern = json.loads(text)
    pattern.update({"title": row["title"], "path": row["path"], "level": row["level"]})
    pattern["origin"].update({k: row["origin"][k] for k in ("title", "authors", "year")})
    return json.dumps(pattern, indent=1, ensure_ascii=False) + "\n"


def skeleton_files(root):
    """[(file name in patterns/<id>/, template text)] in name order; a .tmpl suffix is dropped (Go would compile the
    template folder otherwise)."""
    folder = Path(root) / "templates" / "pattern"
    return [(f.name.removesuffix(TEMPLATE_SUFFIX), f.read_text(encoding="utf-8")) for f in sorted(folder.iterdir()) if f.is_file()]


def create(root, pid):
    """Validate the id, flip the catalogue row, then write patterns/<id>/; return the new folder."""
    root = Path(root)
    if not ID_PATTERN.fullmatch(pid):
        raise NewPatternError(f"{pid!r}: an id starts with a lowercase letter and uses only a-z, 0-9 and _")
    target = root / "patterns" / pid
    if target.exists():
        raise NewPatternError(f"patterns/{pid} already exists")
    files = skeleton_files(root)
    row = flip_to_written(root, pid)
    target.mkdir(parents=True)
    for name, text in files:
        text = text.replace("__ID__", pid)
        (target / name).write_text(prefill(text, row) if name == "pattern.json" else text, encoding="utf-8")
    return target


def main(argv):
    if len(argv) != 2:
        print("usage: new_pattern.py <id>   (make new P=<id>)", file=sys.stderr)
        return 2
    try:
        target = create(ROOT, argv[1])
    except NewPatternError as err:
        print(f"error: {err}", file=sys.stderr)
        return 1
    print(f"created {target.relative_to(ROOT)}/ and set it written in catalogue.json")
    print("next: fill pattern.json and the TODOs in the .go files, then make compare, make trace, make verify")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
