import json
import tempfile
import unittest
from pathlib import Path

from helpers import ROOT, write
import stamp
import stamp_hash

BOOK = {"title": "B", "url": "https://x.example/", "kind": "book"}


def pattern(**over):
    p = {"id": "demo", "chapters": {"1": [5], "2": [6]}, "references": [BOOK]}
    p.update(over)
    return p


class StampChapterTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)

    def path(self, p):
        return write(self.tmp.name, "patterns/demo/pattern.json", json.dumps(p))

    def read(self, path):
        return json.loads(Path(path).read_text(encoding="utf-8"))

    def test_writes_entry_with_hash(self):
        path = self.path(pattern())
        stamp.stamp_chapter(path, "1", "owner", "2026-12-03")
        got = self.read(path)["chapter_checked"]
        self.assertEqual(got, [{"by": "owner", "date": "2026-12-03", "edition": "1",
                                "hash": stamp_hash.chapter_hash(pattern(), "1")}])

    def test_replaces_only_that_edition(self):
        path = self.path(pattern())
        stamp.stamp_chapter(path, "1", "a", "2026-01-01")
        stamp.stamp_chapter(path, "2", "b", "2026-01-02")
        stamp.stamp_chapter(path, "1", "c", "2026-01-03")
        got = self.read(path)["chapter_checked"]
        self.assertEqual([(s["edition"], s["by"]) for s in got], [("1", "c"), ("2", "b")])

    def test_stamp_restamps_after_an_edit(self):
        path = self.path(pattern())
        stamp.stamp_chapter(path, "1", "a", "d")
        p = self.read(path)
        p["chapters"]["1"] = [7]
        write(self.tmp.name, "patterns/demo/pattern.json", json.dumps(p))
        stamp.stamp_chapter(path, "1", "a", "d")
        self.assertEqual(self.read(path)["chapter_checked"][0]["hash"], stamp_hash.chapter_hash(self.read(path), "1"))

    def test_rejects_bad_edition_and_missing_chapters(self):
        path = self.path(pattern(chapters={"1": [5]}))
        with self.assertRaises(ValueError):
            stamp.stamp_chapter(path, "3", "a", "d")
        with self.assertRaises(ValueError):
            stamp.stamp_chapter(path, "2", "a", "d")

    def test_empty_by_is_refused(self):
        path = self.path(pattern())
        with self.assertRaises(ValueError):
            stamp.stamp_chapter(path, "1", "  ", "d")
        self.assertEqual(stamp.main(["stamp.py", "demo", "1", "", self.tmp.name]), 1)
        self.assertNotIn("chapter_checked", self.read(path))

    def test_bad_shapes_are_refused_with_one_line(self):
        bad = ["[]", json.dumps(pattern(chapters=[5])), json.dumps(pattern(chapter_checked={"a": 1})),
               json.dumps(pattern(chapter_checked=["x"]))]
        for text in bad:
            with self.subTest(text=text):
                path = write(self.tmp.name, "patterns/demo/pattern.json", text)
                with self.assertRaises(ValueError):
                    stamp.stamp_chapter(path, "1", "a", "d")
                self.assertEqual(stamp.main(["stamp.py", "demo", "1", "owner", self.tmp.name]), 1)

    def test_malformed_json_is_refused(self):
        write(self.tmp.name, "patterns/demo/pattern.json", "{nope")
        self.assertEqual(stamp.main(["stamp.py", "demo", "1", "owner", self.tmp.name]), 1)

    def test_round_trip_on_real_pattern_changes_only_chapter_checked_lines(self):
        on_disk = (ROOT / "patterns/quorum_reads_writes/pattern.json").read_text(encoding="utf-8")
        data = json.loads(on_disk)
        # the committed file is already in the tool's format, so a stamp never reformats it
        self.assertEqual(json.dumps(data, indent=1, ensure_ascii=False) + "\n", on_disk)
        data.pop("chapter_checked", None)  # start unstamped, whatever the real file carries
        real = json.dumps(data, indent=1, ensure_ascii=False) + "\n"
        path = write(self.tmp.name, "patterns/demo/pattern.json", real)
        for by in ("first", "second"):
            stamp.stamp_chapter(path, "1", by, "2026-12-03")
            lines = path.read_text(encoding="utf-8").split("\n")
            start = next(i for i, ln in enumerate(lines) if ln.startswith(' "chapter_checked": ['))
            end = next(i for i in range(start, len(lines)) if lines[i] in (" ],", " ]"))
            self.assertEqual("\n".join(lines[:start] + lines[end + 1:]), real)

    def test_main_usage_and_success(self):
        self.assertEqual(stamp.main(["stamp.py"]), 2)
        path = self.path(pattern())
        self.assertEqual(stamp.main(["stamp.py", "demo", "1", "owner", self.tmp.name]), 0)
        self.assertIn("chapter_checked", self.read(path))
        self.assertEqual(stamp.main(["stamp.py", "nope", "1", "owner", self.tmp.name]), 1)


if __name__ == "__main__":
    unittest.main()
