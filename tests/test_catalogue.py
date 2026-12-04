import json
import unittest

from helpers import FakeTree, site_tree
import catalogue


def by_id(pid):
    return next(p for p in catalogue.load_patterns(site_tree()) if p["id"] == pid)


class LoadTest(unittest.TestCase):
    def test_sorted_by_title(self):
        titles = [p["title"] for p in catalogue.load_patterns(site_tree())]
        self.assertEqual(titles, ["Alpha retry", "Beta cache"])

    def test_unparseable_pattern_is_skipped(self):
        tree = FakeTree({"patterns/bad/pattern.json": "{"})
        self.assertEqual(catalogue.load_patterns(tree), [])

    def test_fixtures_are_not_real_patterns(self):
        # the pattern checks only scan root patterns/, so the fixtures stay out of them
        self.assertEqual(catalogue.load_patterns(FakeTree({"tests/fixtures/site/patterns/a/pattern.json": "{}"})), [])


class StampTest(unittest.TestCase):
    def test_stamped_edition(self):
        self.assertEqual(catalogue.stamped_editions(by_id("alpha")), {"1"})

    def test_unstamped_pattern(self):
        self.assertEqual(catalogue.stamped_editions(by_id("beta")), set())

    def test_changed_chapters_void_the_stamp(self):
        p = by_id("alpha")
        p["chapters"] = {"1": [9]}
        self.assertEqual(catalogue.stamped_editions(p), set())

    def test_changed_book_reference_voids_the_stamp(self):
        p = by_id("alpha")
        p["references"][1]["url"] = "https://example.org/other"
        self.assertEqual(catalogue.stamped_editions(p), set())


class MalformedTest(unittest.TestCase):
    def broken(self, **changes):
        p = by_id("alpha")
        p.update(changes)
        return p

    def test_chapters_null(self):
        p = self.broken(chapters=None)
        self.assertEqual(catalogue.stamped_editions(p), set())
        self.assertEqual(catalogue.visible_chapters(p), {})
        self.assertEqual([r["kind"] for r in catalogue.visible_references(p)], ["paper"])

    def test_references_not_a_list(self):
        p = self.broken(references="x")
        self.assertEqual(catalogue.visible_references(p), [])
        self.assertEqual(catalogue.stamped_editions(p), set())

    def test_references_with_a_non_object(self):
        p = self.broken(references=["x", {"kind": "paper", "title": "T", "url": "https://x.example/"}])
        self.assertEqual(catalogue.stamped_editions(p), set())
        self.assertEqual(len(catalogue.visible_references(p)), 1)

    def test_chapter_values_must_be_lists_of_ints(self):
        for bad in ("3", None, [3, "4"], [True], {"a": 1}):
            with self.subTest(bad=bad):
                p = by_id("alpha")
                p["chapters"] = {"1": bad}
                p["chapter_checked"][0]["hash"] = catalogue.chapter_hash(p, "1")
                self.assertEqual(catalogue.stamped_editions(p), {"1"})
                self.assertEqual(catalogue.visible_chapters(p), {})

    def test_chapter_checked_not_a_list(self):
        self.assertEqual(catalogue.stamped_editions(self.broken(chapter_checked={"edition": "1"})), set())

    def test_build_does_not_crash_on_null_chapters(self):
        import build, json
        from helpers import site_tree
        tree = site_tree()
        p = json.loads(tree.files["patterns/alpha/pattern.json"])
        p["chapters"] = None
        tree.files["patterns/alpha/pattern.json"] = json.dumps(p).encode()
        self.assertNotIn("Book chapter", build.build_files(tree)["index.html"])


class VisibilityTest(unittest.TestCase):
    def test_stamped_book_reference_shown(self):
        kinds = [r["kind"] for r in catalogue.visible_references(by_id("alpha"))]
        self.assertEqual(kinds, ["paper", "book"])

    def test_unstamped_book_reference_hidden(self):
        kinds = [r["kind"] for r in catalogue.visible_references(by_id("beta"))]
        self.assertEqual(kinds, ["paper"])

    def test_book_reference_of_another_edition_hidden(self):
        p = by_id("alpha")
        p["references"][1]["title"] = p["references"][1]["title"].replace("1st", "2nd")
        self.assertEqual([r["kind"] for r in catalogue.visible_references(p)], ["paper"])

    def test_chapters_only_for_stamped_editions(self):
        self.assertEqual(catalogue.visible_chapters(by_id("alpha")), {"1": [3]})
        self.assertEqual(catalogue.visible_chapters(by_id("beta")), {})

    def test_real_pattern_stamp_is_current(self):
        from helpers import ROOT
        from checks.tree import DiskTree
        p = next(q for q in catalogue.load_patterns(DiskTree(ROOT)) if q["id"] == "quorum_reads_writes")
        self.assertEqual(catalogue.visible_chapters(p), {"1": [5]})


if __name__ == "__main__":
    unittest.main()
