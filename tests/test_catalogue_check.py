import json
import unittest

from helpers import FakeTree
from checks import catalogue as check
from checks.levels import path_order_problems


def row(pid, status="planned", path="p1", level=1, **extra):
    r = {"id": pid, "title": pid.title(), "status": status, "path": path, "level": level,
         "origin": {"title": "A paper", "authors": "A. Author", "year": 1990}}
    if status == "planned":
        r["origin_checked"] = False
    return {**r, **extra}


def tree(rows, paths, patterns=None):
    files = {"catalogue.json": json.dumps({"patterns": rows}), "paths.json": json.dumps({"paths": paths})}
    for pid, data in (patterns or {}).items():
        files[f"patterns/{pid}/pattern.json"] = json.dumps(data)
    return FakeTree(files)


def path(members, pid="p1"):
    return {"id": pid, "title": "One", "summary": "Short summary.", "patterns": members}


def good():
    return tree([row("a", "written"), row("b", level=2)], [path(["a", "b"])], {"a": {"title": "A", "path": "p1", "level": 1, "requires": []}})


class CatalogueCheckTest(unittest.TestCase):
    def test_clean_tree_passes(self):
        self.assertEqual(check.check(good()), [])

    def test_missing_files_are_problems(self):
        self.assertEqual(len(check.check(FakeTree({}))), 2)

    def test_duplicate_id(self):
        t = tree([row("a"), row("a")], [path(["a"])])
        self.assertIn("catalogue: id 'a' is used twice", check.check(t))

    def test_written_without_a_folder(self):
        t = tree([row("a", "written")], [path(["a"])])
        self.assertTrue(any("pattern.json is missing" in p for p in check.check(t)))

    def test_planned_with_a_folder(self):
        t = tree([row("a")], [path(["a"])], {"a": {"path": "p1", "level": 1}})
        self.assertTrue(any("planned, but patterns/a/pattern.json exists" in p for p in check.check(t)))

    def test_folder_without_a_row(self):
        t = tree([row("a")], [path(["a"])], {"zed": {}})
        self.assertIn("patterns/zed has no catalogue row", check.check(t))

    def test_id_in_no_path_and_in_two_paths(self):
        t = tree([row("a"), row("b")], [path(["a"]), path(["a", "b"], "p2")])
        problems = check.check(t)
        self.assertTrue(any("'a': in 2 paths" in p for p in problems))

    def test_path_id_not_in_catalogue(self):
        t = tree([row("a")], [path(["a", "ghost"])])
        self.assertTrue(any("'ghost' is not a catalogue id" in p for p in check.check(t)))

    def test_row_path_must_exist(self):
        t = tree([row("a", path="nowhere")], [path(["a"])])
        self.assertTrue(any("not in paths.json" in p for p in check.check(t)))

    def test_written_pattern_path_must_equal_catalogue_path(self):
        t = tree([row("a", "written")], [path(["a"])], {"a": {"title": "A", "path": "other", "level": 1}})
        self.assertTrue(any("path 'other' differs" in p for p in check.check(t)))

    def test_planned_row_must_mark_unchecked_origin(self):
        r = row("a")
        del r["origin_checked"]
        self.assertTrue(any("origin_checked" in p for p in check.check(tree([r], [path(["a"])]))))

    def test_no_chapter_numbers(self):
        t = tree([row("a", chapters={"1": [5]})], [path(["a"])])
        self.assertTrue(any("no chapter numbers" in p for p in check.check(t)))

    def test_long_path_summary(self):
        p = path(["a"])
        p["summary"] = " ".join(["word"] * 31)
        self.assertTrue(any("summary has 31 words" in x for x in check.check(tree([row("a")], [p]))))

    def test_level_one_after_a_higher_level(self):
        t = tree([row("a", level=2), row("b", level=1)], [path(["a", "b"])])
        self.assertTrue(any("level 1 pattern b comes after a" in p for p in check.check(t)))

    def test_requires_must_come_first(self):
        t = tree([row("a", "written", level=2), row("b", "written", level=2)], [path(["a", "b"])],
                 {"a": {"title": "A", "path": "p1", "level": 2, "requires": ["b"]}, "b": {"title": "B", "path": "p1", "level": 2, "requires": []}})
        self.assertTrue(any("a comes before b, which it requires" in p for p in check.check(t)))

    def test_written_title_must_equal_catalogue_title(self):
        t = tree([row("a", "written")], [path(["a"])], {"a": {"title": "Other", "path": "p1", "level": 1}})
        self.assertTrue(any("title 'Other' differs from the catalogue's 'A'" in p for p in check.check(t)))

    def malformed(self, requires):
        return tree([row("a", "written")], [path(["a"])], {"a": {"title": "A", "path": "p1", "level": 1, "requires": requires}})

    def test_malformed_requires_is_a_problem_not_a_crash(self):
        for bad in ("b", {"x": 1}, [1], [["b"]], 5):
            self.assertIn("a: requires must be a list of string ids", check.check(self.malformed(bad)), bad)

    def test_requires_must_name_a_catalogue_id(self):
        self.assertTrue(any("requires 'ghost', which is not a catalogue id" in p for p in check.check(self.malformed(["ghost"]))))

    def cross(self, first, second):
        rows = [row("a", "written", path=first), row("b", "written", path=second)]
        paths = [path(["a"], "p1"), path(["b"], "p2")]
        return tree(rows, paths, {"a": {"title": "A", "path": "p1", "level": 1, "requires": ["b"]},
                                  "b": {"title": "B", "path": "p2", "level": 1}})

    def test_cross_path_requirement_must_come_earlier(self):
        self.assertTrue(any("requires 'b', which comes later in the learning order" in p for p in check.check(self.cross("p1", "p2"))))

    def test_cross_path_requirement_in_an_earlier_path_passes(self):
        rows = [row("a", "written", path="p2"), row("b", "written", path="p1")]
        paths = [path(["b"], "p1"), path(["a"], "p2")]
        t = tree(rows, paths, {"a": {"title": "A", "path": "p2", "level": 1, "requires": ["b"]},
                               "b": {"title": "B", "path": "p1", "level": 1}})
        self.assertEqual(check.check(t), [])

    def test_written_pattern_missing_from_paths_is_a_problem(self):
        t = tree([row("a", "written"), row("b")], [path(["b"])], {"a": {"title": "A", "path": "p1", "level": 1}})
        self.assertTrue(any("a: is not in paths.json" in p for p in check.check(t)))

    def test_requirement_missing_from_paths_is_a_problem(self):
        t = tree([row("a", "written"), row("b")], [path(["a"])],
                 {"a": {"title": "A", "path": "p1", "level": 1, "requires": ["b"]}})
        self.assertTrue(any("requires 'b', which is not in the learning order" in p for p in check.check(t)))


class PathOrderTest(unittest.TestCase):
    def test_requirement_in_another_path_is_ignored(self):
        self.assertEqual(path_order_problems("p", ["a"], {"a": 2}, {"a": ["elsewhere"]}), [])

    def test_all_level_one_first_is_fine(self):
        self.assertEqual(path_order_problems("p", ["a", "b", "c"], {"a": 1, "b": 1, "c": 3}, {}), [])


class RealRepoTest(unittest.TestCase):
    def test_the_real_catalogue_and_paths_pass(self):
        from pathlib import Path
        from checks.tree import DiskTree
        root = Path(__file__).resolve().parent.parent
        self.assertEqual(check.check(DiskTree(root)), [])
        data = json.loads((root / "catalogue.json").read_text())["patterns"]
        paths = json.loads((root / "paths.json").read_text())["paths"]
        self.assertEqual(len(data), 48)
        self.assertEqual(len(paths), 5)


if __name__ == "__main__":
    unittest.main()
