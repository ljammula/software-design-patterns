import json
import unittest

from helpers import FakeTree
from checks import stamps
import stamp_hash

BOOK = {"title": "B", "url": "https://x.example/", "kind": "book"}


def base():
    return {"id": "demo", "chapters": {"1": [5]}, "references": [BOOK], "summary": "s", "problem": "p",
            "use_when": "u", "not_for": "n", "cost": "c", "breaks_when": "b", "flow": [], "confused_with": [],
            "checks": [], "pitch": {}}


def release(p):
    """Every problem, including the release gate."""
    return stamps.check_tree(FakeTree({"patterns/demo/pattern.json": json.dumps(p)}))


def check(p):
    """The stamp problems alone: the release gate's missing-stamp line is tested apart."""
    return [line for line in release(p) if not line.endswith("not overlap-checked")]


def chapter_stamp(p, edition="1"):
    return {"by": "o", "date": "d", "edition": edition, "hash": stamp_hash.chapter_hash(p, edition)}


class StampsTest(unittest.TestCase):
    def test_no_stamps_is_fine(self):
        self.assertEqual(check(base()), [])

    def test_valid_chapter_stamp_passes(self):
        p = base()
        p["chapter_checked"] = [chapter_stamp(p)]
        self.assertEqual(check(p), [])

    def test_non_string_edition_is_a_shape_problem_not_a_crash(self):
        p = base()
        p["chapter_checked"] = [{"by": "o", "date": "d", "edition": ["1"], "hash": "x"}]
        self.assertEqual(check(p), ["demo: chapter_checked must be a list of {by, date, edition, hash}"])

    def test_chapter_edit_makes_stamp_stale(self):
        p = base()
        p["chapter_checked"] = [chapter_stamp(p)]
        p["chapters"] = {"1": [6]}
        self.assertEqual(check(p), ["demo: chapter_checked edition 1 is stale, re-stamp"])

    def test_book_reference_edit_makes_stamp_stale(self):
        p = base()
        p["chapter_checked"] = [chapter_stamp(p)]
        p["references"] = [dict(BOOK, url="https://y.example/")]
        self.assertEqual(len(check(p)), 1)

    def test_empty_by_or_date_is_a_problem(self):
        for field in ("by", "date"):
            with self.subTest(field):
                p = base()
                p["chapter_checked"] = [dict(chapter_stamp(p), **{field: " "})]
                self.assertIn(f"demo: chapter_checked entry 0 needs a non-empty {field}", check(p))
        p = base()
        p["owner_read"] = {"by": "", "date": "d", "hash": stamp_hash.prose_hash(p)}
        self.assertIn("demo: owner_read needs a non-empty by", check(p))
        p["owner_read"] = {"by": "o", "date": 5, "hash": stamp_hash.prose_hash(p)}
        self.assertIn("demo: owner_read needs a non-empty date", check(p))
        p = base()
        p["overlap_checked"] = {"date": "", "source": "s", "hash": stamp_hash.prose_hash(p)}
        self.assertIn("demo: overlap_checked needs a non-empty date", check(p))

    def test_edition_must_be_a_chapters_key(self):
        p = base()
        p["chapter_checked"] = [dict(chapter_stamp(p), edition="2")]
        self.assertEqual(check(p), ["demo: chapter_checked edition '2' is not a key of chapters"])

    def test_duplicate_editions(self):
        p = base()
        p["chapter_checked"] = [chapter_stamp(p), chapter_stamp(p)]
        self.assertEqual(check(p), ["demo: chapter_checked has edition '1' twice"])

    def test_malformed_chapter_stamp(self):
        p = base()
        p["chapter_checked"] = [{"by": "o"}]
        self.assertIn("must be a list", check(p)[0])

    def test_valid_prose_stamps_pass(self):
        p = base()
        h = stamp_hash.prose_hash(p)
        p["overlap_checked"] = {"date": "d", "source": "s", "hash": h}
        p["owner_read"] = {"by": "o", "date": "d", "hash": h}
        self.assertEqual(check(p), [])

    def test_prose_edit_makes_each_stamp_stale(self):
        for name in ("overlap_checked", "owner_read"):
            with self.subTest(name):
                p = base()
                p[name] = {"by": "o", "date": "d", "source": "s", "hash": stamp_hash.prose_hash(p)}
                p["problem"] = "edited"
                advice = "re-run make overlap" if name == "overlap_checked" else "re-stamp"
                self.assertEqual(release(p), [f"demo: {name} is stale, {advice}"])

    def test_prose_stamp_without_hash(self):
        p = base()
        p["owner_read"] = {"by": "o"}
        self.assertIn("with a hash", check(p)[0])

    def test_release_gate_needs_a_stamp(self):
        self.assertEqual(release(base()), ["demo: not overlap-checked"])

    def test_release_gate_accepts_overlap_checked_or_owner_read(self):
        p = base()
        p["overlap_checked"] = {"date": "d", "source": "s", "hash": stamp_hash.prose_hash(p)}
        self.assertEqual(release(p), [])
        q = base()
        q["owner_read"] = {"by": "o", "date": "d", "hash": stamp_hash.prose_hash(q)}
        self.assertEqual(release(q), [])

    def test_overlap_stamp_needs_its_source(self):
        p = base()
        p["overlap_checked"] = {"date": "d", "hash": stamp_hash.prose_hash(p)}
        self.assertEqual(release(p), ["demo: overlap_checked needs a non-empty source"])


if __name__ == "__main__":
    unittest.main()
