"""Catalogue and paths: every planned pattern id has one row in catalogue.json and one place in paths.json, and
a row says "written" exactly when patterns/<id>/pattern.json exists."""
import json
import re

from checks.levels import over_words, path_order_problems, valid_level
from checks.tree import DiskTree

CATALOGUE = "catalogue.json"
PATHS = "paths.json"
STATUSES = ("written", "planned")
SUMMARY_WORDS = 30
PATTERN_FILE = re.compile(r"patterns/([^/]+)/pattern\.json")


def filled(value):
    return isinstance(value, str) and bool(value.strip())


def read_list(tree, name, key):
    """(list of objects under `key`, problems) for a root JSON file; a missing file is a problem."""
    if name not in tree.paths():
        return [], [f"{name} is missing"]
    try:
        data = json.loads(tree.read_bytes(name).decode("utf-8"))
    except (ValueError, UnicodeDecodeError) as e:
        return [], [f"{name}: cannot parse: {e}"]
    items = data.get(key) if isinstance(data, dict) else None
    if not isinstance(items, list) or not all(isinstance(i, dict) for i in items):
        return [], [f"{name}: {key} must be a list of objects"]
    return items, []


def origin_problems(label, row):
    origin = row.get("origin")
    if not (isinstance(origin, dict) and filled(origin.get("title")) and filled(origin.get("authors"))
            and isinstance(origin.get("year"), int) and not isinstance(origin.get("year"), bool)):
        return [f"{label}: origin needs a title, authors and an integer year"]
    if row.get("status") == "planned" and row.get("origin_checked") is not False:
        return [f"{label}: a planned row marks its origin with origin_checked false"]
    return []


def row_problems(row, path_ids):
    label = f"catalogue {row.get('id')!r}"
    problems = [f"{label}: {f} is missing or empty" for f in ("id", "title") if not filled(row.get(f))]
    if row.get("status") not in STATUSES:
        problems.append(f"{label}: status must be written or planned")
    if row.get("path") not in path_ids:
        problems.append(f"{label}: path {row.get('path')!r} is not in paths.json")
    if not valid_level(row.get("level")):
        problems.append(f"{label}: level must be 1, 2 or 3")
    if "chapters" in row or "chapter" in row:
        problems.append(f"{label}: no chapter numbers in the catalogue")
    return problems + origin_problems(label, row)


def duplicates(ids):
    return sorted({i for i in ids if ids.count(i) > 1})


def folder_problems(rows, tree):
    """Status against the patterns/ folders, both ways."""
    folders = {m.group(1) for m in map(PATTERN_FILE.fullmatch, tree.paths()) if m}
    problems = []
    for row in rows:
        has = row.get("id") in folders
        if row.get("status") == "written" and not has:
            problems.append(f"catalogue {row.get('id')!r}: written, but patterns/{row.get('id')}/pattern.json is missing")
        if row.get("status") == "planned" and has:
            problems.append(f"catalogue {row.get('id')!r}: planned, but patterns/{row.get('id')}/pattern.json exists")
    known = {r.get("id") for r in rows}
    return problems + [f"patterns/{f} has no catalogue row" for f in sorted(folders - known)]


def path_shape_problems(path, ids):
    label = f"paths {path.get('id')!r}"
    problems = [f"{label}: {f} is missing or empty" for f in ("id", "title", "summary") if not filled(path.get(f))]
    problems += over_words(label, "summary", path.get("summary"), SUMMARY_WORDS)
    members = path.get("patterns")
    if not (isinstance(members, list) and members):
        return problems + [f"{label}: patterns must be a non-empty list"]
    problems += [f"{label}: {m!r} is not a catalogue id" for m in members if m not in ids]
    return problems + [f"{label}: {m!r} is listed twice" for m in duplicates(members)]


def membership_problems(paths, rows):
    """Each catalogue id sits in exactly one path, the one its row names."""
    home = {}
    for path in paths:
        for m in path.get("patterns") if isinstance(path.get("patterns"), list) else []:
            home.setdefault(m, []).append(path.get("id"))
    problems = []
    for row in rows:
        found = home.get(row.get("id"), [])
        if len(found) != 1:
            problems.append(f"catalogue {row.get('id')!r}: in {len(found)} paths, expected 1")
        elif found[0] != row.get("path"):
            problems.append(f"catalogue {row.get('id')!r}: path {row.get('path')!r} but listed under {found[0]!r}")
    return problems


def load_written(tree, rows):
    """{id: parsed pattern.json} for the written rows that parse; the patterns check reports the rest."""
    found = {}
    for row in rows:
        path = f"patterns/{row.get('id')}/pattern.json"
        if row.get("status") != "written" or path not in tree.paths():
            continue
        try:
            data = json.loads(tree.read_bytes(path).decode("utf-8"))
        except (ValueError, UnicodeDecodeError):
            continue
        if isinstance(data, dict):
            found[row["id"]] = data
    return found


def written_problems(rows, written):
    """A written pattern's own path and level equal its catalogue row."""
    problems = []
    for row in rows:
        data = written.get(row.get("id"))
        if data and data.get("path") != row.get("path"):
            problems.append(f"{row['id']}: path {data.get('path')!r} differs from the catalogue's {row.get('path')!r}")
        if data and data.get("level") != row.get("level"):
            problems.append(f"{row['id']}: level {data.get('level')!r} differs from the catalogue's {row.get('level')!r}")
    return problems


def title_problems(rows, written):
    """A written pattern's own title equals its catalogue row's."""
    return [
        f"{row['id']}: title {written[row['id']].get('title')!r} differs from the catalogue's {row.get('title')!r}"
        for row in rows
        if row.get("id") in written and written[row["id"]].get("title") != row.get("title")
    ]


def learning_order(paths):
    """{id: position} over every path in paths.json order, then each path's own order."""
    order = {}
    for path in paths:
        for m in path.get("patterns", []) if isinstance(path.get("patterns"), list) else []:
            if isinstance(m, str):
                order.setdefault(m, len(order))
    return order


def requires_problems(pid, data, rows, order, home):
    """Problems with one written pattern's place and `requires`: it is in paths.json; `requires` is a list of catalogue
    ids, each in the learning order and earlier than the pattern (a requirement inside the same path is held to the
    within-path order check)."""
    problems = [] if pid in order else [f"{pid}: is not in paths.json, so it has no place in the learning order"]
    need = data.get("requires")
    if need is None:
        return problems
    if not isinstance(need, list) or not all(isinstance(n, str) for n in need):
        return problems + [f"{pid}: requires must be a list of string ids"]
    known = {r.get("id") for r in rows}
    problems += [f"{pid}: requires {n!r}, which is not a catalogue id" for n in need if n not in known]
    problems += [f"{pid}: requires {n!r}, which is not in the learning order" for n in need if n in known and n not in order]
    return problems + [
        f"{pid}: requires {n!r}, which comes later in the learning order"
        for n in need
        if n in order and pid in order and home.get(n) != home.get(pid) and order[n] > order[pid]
    ]


def all_requires_problems(rows, paths, written):
    order = learning_order(paths)
    home = {r.get("id"): r.get("path") for r in rows}
    problems = []
    for pid, data in written.items():
        problems += requires_problems(pid, data, rows, order, home)
    return problems


def order_problems(paths, rows, written):
    levels = {r.get("id"): r.get("level") for r in rows}
    requires = {pid: p["requires"] for pid, p in written.items()
                if isinstance(p.get("requires"), list) and all(isinstance(n, str) for n in p["requires"])}
    problems = []
    for path in paths:
        members = [m for m in path.get("patterns", []) if isinstance(m, str)] if isinstance(path.get("patterns"), list) else []
        problems += path_order_problems(path.get("id"), members, levels, requires)
    return problems


def check(tree):
    rows, problems = read_list(tree, CATALOGUE, "patterns")
    paths, more = read_list(tree, PATHS, "paths")
    problems += more
    if problems:
        return problems
    path_ids = [p.get("id") for p in paths]
    ids = [r.get("id") for r in rows]
    problems += [f"catalogue: id {i!r} is used twice" for i in duplicates(ids)]
    problems += [f"paths: id {i!r} is used twice" for i in duplicates(path_ids)]
    for row in rows:
        problems += row_problems(row, path_ids)
    for path in paths:
        problems += path_shape_problems(path, ids)
    written = load_written(tree, rows)
    return (problems + folder_problems(rows, tree) + membership_problems(paths, rows)
            + written_problems(rows, written) + title_problems(rows, written)
            + all_requires_problems(rows, paths, written) + order_problems(paths, rows, written))


def run(root, env, tree=None):
    return check(tree or DiskTree(root))
