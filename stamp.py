"""Owner, or the main session under an explicit owner delegation: record a chapter check for one edition. Usage: stamp.py <id> <edition> <by> [root]."""
import datetime
import json
import sys
from pathlib import Path

import stamp_hash

EDITIONS = ("1", "2")


def _validated(pattern, edition, by, path):
    """Raise ValueError (one line) unless the pattern file and arguments can be stamped."""
    if not isinstance(by, str) or not by.strip():
        raise ValueError("BY must not be empty")
    if edition not in EDITIONS:
        raise ValueError(f"edition must be one of {EDITIONS}, got {edition!r}")
    if not isinstance(pattern, dict):
        raise ValueError(f"{path} is not a JSON object")
    if not isinstance(pattern.get("chapters"), dict):
        raise ValueError(f"{path}: chapters must be an object")
    stamps = pattern.get("chapter_checked", [])
    if not (isinstance(stamps, list) and all(isinstance(s, dict) for s in stamps)):
        raise ValueError(f"{path}: chapter_checked must be a list of objects")
    if edition not in pattern["chapters"]:
        raise ValueError(f"{path} has no chapters for edition {edition}")


def _with_stamps(pattern, stamps):
    """The pattern with chapter_checked set, placed right after chapters so no other line changes."""
    out = {}
    for key, value in pattern.items():
        if key == "chapter_checked":
            continue
        out[key] = value
        if key == "chapters":
            out["chapter_checked"] = stamps
    return out


def stamp_chapter(path, edition, by, today):
    """Write or replace the edition's entry in chapter_checked, pinned to the current hash."""
    try:
        pattern = json.loads(Path(path).read_text(encoding="utf-8"))
    except json.JSONDecodeError as e:
        raise ValueError(f"{path} is not valid JSON: {e}") from e
    _validated(pattern, edition, by, path)
    entry = {"by": by, "date": today, "edition": edition, "hash": stamp_hash.chapter_hash(pattern, edition)}
    kept = [s for s in pattern.get("chapter_checked", []) if s.get("edition") != edition]
    stamps = sorted(kept + [entry], key=lambda s: str(s.get("edition")))
    text = json.dumps(_with_stamps(pattern, stamps), indent=1, ensure_ascii=False) + "\n"
    Path(path).write_text(text, encoding="utf-8")
    return entry


def main(argv):
    if len(argv) not in (4, 5):
        print(__doc__.strip(), file=sys.stderr)
        return 2
    pid, edition, by = argv[1:4]
    root = Path(argv[4]) if len(argv) == 5 else Path(__file__).resolve().parent
    try:
        entry = stamp_chapter(root / "patterns" / pid / "pattern.json", edition, by, datetime.date.today().isoformat())
    except (OSError, ValueError) as e:
        print(f"stamp failed: {str(e).splitlines()[0]}", file=sys.stderr)
        return 1
    print(f"{pid}: chapter_checked edition {edition} stamped {entry['hash'][:12]}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
