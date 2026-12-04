"""Review stamps pin a hash; an edit to the pinned content makes the stamp stale."""
import stamp_hash
from checks.patterns import filled, load_patterns
from checks.tree import DiskTree

PROSE_STAMPS = {"overlap_checked": ("date", "source"), "owner_read": ("by", "date")}
STALE_ADVICE = {"overlap_checked": "re-run make overlap"}
CHAPTER_FIELDS = ("by", "date")


def chapter_stamp_problems(pid, p):
    stamps = p.get("chapter_checked")
    if stamps is None:
        return []
    if not (isinstance(stamps, list) and all(isinstance(s, dict) and isinstance(s.get("edition"), str) and "hash" in s for s in stamps)):
        return [f"{pid}: chapter_checked must be a list of {{by, date, edition, hash}}"]
    chapters = p.get("chapters") if isinstance(p.get("chapters"), dict) else {}
    problems = []
    for i, s in enumerate(stamps):
        problems += [f"{pid}: chapter_checked entry {i} needs a non-empty {f}" for f in CHAPTER_FIELDS if not filled(s.get(f))]
        problems += _edition_problems(pid, p, chapters, s)
    editions = [s["edition"] for s in stamps]
    problems += [f"{pid}: chapter_checked has edition {e!r} twice" for e in dict.fromkeys(editions) if editions.count(e) > 1]
    return problems


def _edition_problems(pid, p, chapters, stamp):
    edition = stamp["edition"]
    if edition not in chapters:
        return [f"{pid}: chapter_checked edition {edition!r} is not a key of chapters"]
    if stamp["hash"] != stamp_hash.chapter_hash(p, edition):
        return [f"{pid}: chapter_checked edition {edition} is stale, re-stamp"]
    return []


def prose_stamp_problems(pid, p):
    problems = []
    for name, fields in PROSE_STAMPS.items():
        stamp = p.get(name)
        if stamp is None:
            continue
        if not isinstance(stamp, dict) or "hash" not in stamp:
            problems.append(f"{pid}: {name} must be an object with a hash")
            continue
        problems += [f"{pid}: {name} needs a non-empty {f}" for f in fields if not filled(stamp.get(f))]
        if stamp["hash"] != stamp_hash.prose_hash(p):
            problems.append(f"{pid}: {name} is stale, {STALE_ADVICE.get(name, 're-stamp')}")
    return problems


def release_problems(pid, p):
    """The release gate: a written pattern carries a stamp that its prose was checked against the owner's book copy
    (`overlap_checked`) or read beside it (`owner_read`). A stamp that is present is judged by prose_stamp_problems."""
    if p.get("overlap_checked") is None and p.get("owner_read") is None:
        return [f"{pid}: not overlap-checked"]
    return []


def check_tree(tree):
    problems = []
    for pid, data, _, _ in load_patterns(tree):
        if isinstance(data, dict):
            problems += chapter_stamp_problems(pid, data) + prose_stamp_problems(pid, data) + release_problems(pid, data)
    return problems


def run(root, env, tree=None):
    return check_tree(tree or DiskTree(root))
