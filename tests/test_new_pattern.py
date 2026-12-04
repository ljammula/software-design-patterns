import json
import shutil
import tempfile
import unittest
from pathlib import Path

from helpers import ROOT, write
import new_pattern


def catalogue(*rows):
    return json.dumps({"patterns": list(rows)}, indent=1, ensure_ascii=False) + "\n"


PLANNED = {"id": "bloom_filter", "title": "Bloom filter", "status": "planned", "path": "p", "level": 1,
           "origin": {"title": "T", "authors": "Bö", "year": 1970}, "origin_checked": False}


class NewPatternTest(unittest.TestCase):
    """On a temp copy: the real template folder, a small catalogue."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        shutil.copytree(ROOT / "templates", self.root / "templates")
        write(self.root, "catalogue.json", catalogue(PLANNED, dict(PLANNED, id="other")))

    def rows(self):
        return {r["id"]: r for r in json.loads((self.root / "catalogue.json").read_text(encoding="utf-8"))["patterns"]}

    def test_creates_the_folder_from_the_templates_with_the_id_filled_in(self):
        target = new_pattern.create(self.root, "bloom_filter")
        names = sorted(p.name for p in target.iterdir())
        self.assertEqual(names, ["compare.go", "compare_test.go", "example.go", "example_test.go", "main.go",
                                 "pattern.json", "trace.go"])
        pattern = json.loads((target / "pattern.json").read_text(encoding="utf-8"))
        self.assertEqual(pattern["id"], "bloom_filter")
        self.assertEqual(pattern["example"]["run"], "go run ./patterns/bloom_filter")
        self.assertEqual((pattern["title"], pattern["path"], pattern["level"]), ("Bloom filter", "p", 1))
        self.assertEqual(pattern["origin"], {"title": "T", "authors": "B\u00f6", "year": 1970, "url": ""})
        self.assertIn('patternID = "bloom_filter"', (target / "trace.go").read_text(encoding="utf-8"))
        self.assertNotIn("__ID__", "".join(p.read_text(encoding="utf-8") for p in target.iterdir()))

    def test_flips_only_its_row_and_keeps_the_file_format(self):
        new_pattern.create(self.root, "bloom_filter")
        rows = self.rows()
        self.assertEqual(rows["bloom_filter"]["status"], "written")
        self.assertNotIn("origin_checked", rows["bloom_filter"])
        self.assertEqual(rows["other"], dict(PLANNED, id="other"))
        self.assertEqual((self.root / "catalogue.json").read_text(encoding="utf-8"), catalogue(rows["bloom_filter"], rows["other"]))

    def test_skeleton_pattern_json_is_not_reviewed_and_not_filled(self):
        from checks import patterns
        target = new_pattern.create(self.root, "bloom_filter")
        data = json.loads((target / "pattern.json").read_text(encoding="utf-8"))
        problems = patterns.review_problems("bloom_filter", data) + patterns.field_problems("bloom_filter", data)
        self.assertIn("bloom_filter: not reviewed", problems)
        self.assertIn("bloom_filter: summary is missing or empty", problems)

    def test_refusals_change_nothing(self):
        before = (self.root / "catalogue.json").read_text(encoding="utf-8")
        for pid in ("Bad-Id", "9lives", "unknown_id"):
            with self.subTest(pid), self.assertRaises(new_pattern.NewPatternError):
                new_pattern.create(self.root, pid)
        self.assertEqual((self.root / "catalogue.json").read_text(encoding="utf-8"), before)
        self.assertFalse((self.root / "patterns").exists())

    def test_an_existing_folder_is_refused(self):
        new_pattern.create(self.root, "bloom_filter")
        with self.assertRaises(new_pattern.NewPatternError):
            new_pattern.create(self.root, "bloom_filter")

    def test_main_reports_usage_and_errors(self):
        self.assertEqual(new_pattern.main(["new_pattern.py"]), 2)
        self.assertEqual(new_pattern.main(["new_pattern.py", "BAD"]), 1)


if __name__ == "__main__":
    unittest.main()
