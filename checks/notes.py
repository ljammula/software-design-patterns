"""notes/<id>.md: every note parses, relates only to written patterns, and its quiz cards are well formed."""
import re

import notes
from checks.patterns import PATTERN_FILE, quiz_problems
from checks.tree import DiskTree

CHECKS_FILE = r"notes/([a-z0-9][a-z0-9-]*)\.checks\.json"


def _written(tree):
    return {m.group(1) for p in tree.paths() if (m := PATTERN_FILE.fullmatch(p))}


def _stray(tree, ids):
    pattern = re.compile(CHECKS_FILE)
    return [f"notes/{m.group(1)}.checks.json: no matching {m.group(1)}.md" for p in tree.paths()
            if (m := pattern.fullmatch(p)) and m.group(1) not in ids]


def check_tree(tree):
    ids = notes.note_ids(tree)
    written = _written(tree)
    problems = _stray(tree, ids)
    for nid in ids:
        try:
            loaded = notes.load_one(tree, nid)
        except notes.NoteError as err:
            problems.append(str(err))
            continue
        problems += [f"notes/{nid}.md: related unknown pattern {r}" for r in loaded["related"] if r not in written]
        problems += quiz_problems(f"notes/{nid}.md", loaded["checks"])
    return problems


def run(root, env, tree=None):
    return check_tree(tree or DiskTree(root))
