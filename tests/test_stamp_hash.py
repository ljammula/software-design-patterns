import unittest

from helpers import ROOT  # noqa: F401  (puts the repo root on sys.path)
import stamp_hash

BOOK = {"title": "Designing Data-Intensive Applications, 1st ed., ch. 5: Replication", "url": "https://x.example/", "kind": "book"}
PAPER = {"title": "A paper", "url": "https://x.example/p", "kind": "paper"}


def pattern(**over):
    p = {"chapters": {"1": [5]}, "references": [PAPER, BOOK], "summary": "s", "problem": "p", "use_when": "u",
         "not_for": "n", "cost": "c", "breaks_when": "b", "flow": [], "confused_with": [], "checks": [], "pitch": {}}
    p.update(over)
    return p


class ChapterHashTest(unittest.TestCase):
    def test_is_a_sha256_hex_digest(self):
        h = stamp_hash.chapter_hash(pattern(), "1")
        self.assertEqual(len(h), 64)
        int(h, 16)

    def test_changes_with_chapters_of_that_edition(self):
        self.assertNotEqual(stamp_hash.chapter_hash(pattern(), "1"),
                            stamp_hash.chapter_hash(pattern(chapters={"1": [6]}), "1"))

    def test_other_edition_chapters_do_not_change_it(self):
        base = stamp_hash.chapter_hash(pattern(), "1")
        self.assertEqual(base, stamp_hash.chapter_hash(pattern(chapters={"1": [5], "2": [6]}), "1"))

    def test_changes_with_book_reference(self):
        other = dict(BOOK, url="https://y.example/")
        self.assertNotEqual(stamp_hash.chapter_hash(pattern(), "1"),
                            stamp_hash.chapter_hash(pattern(references=[PAPER, other]), "1"))

    def test_non_book_reference_does_not_change_it(self):
        other = dict(PAPER, title="renamed")
        self.assertEqual(stamp_hash.chapter_hash(pattern(), "1"),
                         stamp_hash.chapter_hash(pattern(references=[other, BOOK]), "1"))


class ProseHashTest(unittest.TestCase):
    def test_changes_with_every_prose_field(self):
        base = stamp_hash.prose_hash(pattern())
        for name in stamp_hash.PROSE_FIELDS:
            with self.subTest(name):
                self.assertNotEqual(base, stamp_hash.prose_hash(pattern(**{name: "changed"})))

    def test_ignores_other_fields(self):
        self.assertEqual(stamp_hash.prose_hash(pattern()), stamp_hash.prose_hash(pattern(title="T", chapters={})))

    def test_key_order_does_not_matter(self):
        a = pattern(pitch={"prompt": "p", "rubric": ["a", "b"]})
        b = pattern(pitch={"rubric": ["a", "b"], "prompt": "p"})
        self.assertEqual(stamp_hash.prose_hash(a), stamp_hash.prose_hash(b))


if __name__ == "__main__":
    unittest.main()
