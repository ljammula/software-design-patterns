import json
import tempfile
import unittest
from pathlib import Path

from helpers import FakeTree, write
from checks import format_lint as fl

BOOK = "Designing Data-Intensive Applications"
WORDS16 = " ".join(["w"] * 16)


class FormatLintTest(unittest.TestCase):
    def test_numbering_token_in_scope_fails(self):
        token = "Fig" + "ure 3-" + "2"
        tree = FakeTree({"patterns/x/pattern.json": f'{{"summary": "see {token}"}}', "README.md": "Tab" + "le 1-" + "1"})
        self.assertEqual(len(fl.check_numbering(tree)), 2)

    def test_numbering_token_out_of_scope_ignored(self):
        self.assertEqual(fl.check_numbering(FakeTree({"plans/plan.md": "Exam" + "ple 1-" + "1"})), [])

    def test_plain_numbering_passes(self):
        self.assertEqual(fl.check_numbering(FakeTree({"notes/a.md": "Figure 3 and Table 2 and 3-4"})), [])

    def test_long_quoted_span_fails_short_passes(self):
        tree = FakeTree({"notes/a.md": f'say "{WORDS16}" and "short one"\n', "docs/b.md": f"say \u201c{WORDS16}\u201d\n"})
        problems = fl.check_quoted_spans(tree)
        self.assertEqual(len(problems), 2)
        self.assertIn("notes/a.md:1", "\n".join(problems))

    def test_html_json_data_block_is_read_by_string_value(self):
        long_text = " ".join(["word"] * 30)
        block = '<script type="application/json" id="d">{"a": "%s", "b": "say \\"%s\\""}</script>' % (long_text, WORDS16)
        problems = fl.check_quoted_spans(FakeTree({"docs/index.html": "<p>ok</p>" + block}))
        self.assertEqual(len(problems), 1, problems)
        self.assertIn("inside a string value", problems[0])

    def test_html_text_outside_the_data_block_is_still_a_span(self):
        page = f'<p>say "{WORDS16}"</p><script type="application/json">{{}}</script>'
        self.assertEqual(len(fl.check_quoted_spans(FakeTree({"docs/index.html": page}))), 1)

    def test_fifteen_word_quote_passes(self):
        self.assertEqual(fl.check_quoted_spans(FakeTree({"notes/a.md": '"' + " ".join(["w"] * 15) + '"'})), [])

    def test_json_string_value_is_not_a_quoted_span(self):
        summary = " ".join(["word"] * 30)
        data = json.dumps({"summary": summary, "title": "short"}, indent=1)
        self.assertEqual(fl.check_quoted_spans(FakeTree({"patterns/x/pattern.json": data})), [])

    def test_json_value_containing_long_quoted_span_fails(self):
        quoted = " ".join(["q"] * 20)
        data = json.dumps({"summary": f'before "{quoted}" after'}, indent=1)
        problems = fl.check_quoted_spans(FakeTree({"patterns/x/pattern.json": data}))
        self.assertEqual(len(problems), 1)
        self.assertIn("patterns/x/pattern.json", problems[0])

    def test_json_nested_values_and_invalid_json(self):
        quoted = " ".join(["q"] * 20)
        nested = json.dumps({"a": [{"b": f'"{quoted}"'}]})
        self.assertEqual(len(fl.check_quoted_spans(FakeTree({"patterns/x/r.json": nested}))), 1)
        self.assertEqual(len(fl.check_quoted_spans(FakeTree({"patterns/x/r.json": f'{{ "{quoted}" '}))), 1)

    def test_blockquote_in_notes_only(self):
        tree = FakeTree({"notes/a.md": "ok\n> quoted\n", "docs/b.md": "> fine here\n", "notes/sub/c.md": "> x\n"})
        self.assertEqual(len(fl.check_blockquotes(tree)), 1)

    def test_images(self):
        tree = FakeTree({"src/og.png": "x", "docs/og.png": "x", "docs/a.svg": "x", "patterns/x/pic.JPG": "x"})
        self.assertEqual(len(fl.check_images(tree)), 2)

    def _cite(self, title, kind="book"):
        refs = [{"kind": kind, "title": title}]
        return fl.check_book_citations(FakeTree({"patterns/x/pattern.json": json.dumps({"references": refs}, indent=1)}))

    def test_citation_both_editions_pass(self):
        self.assertEqual(self._cite(f"{BOOK}, 2nd ed., ch. 14: Trouble"), [])
        self.assertEqual(self._cite(f"{BOOK}, 1st ed., ch. 12: Consistency"), [])
        self.assertEqual(self._cite(f"{BOOK}, 2nd ed., ch. 1: Trade-offs"), [])

    def test_citation_out_of_range_fails(self):
        self.assertEqual(len(self._cite(f"{BOOK}, 2nd ed., ch. 15: X")), 1)
        self.assertEqual(len(self._cite(f"{BOOK}, 1st ed., ch. 13: X")), 1)
        self.assertEqual(len(self._cite(f"{BOOK}, 2nd ed., ch. 0: X")), 1)

    def test_citation_bad_form_fails_and_has_line(self):
        problems = self._cite(f"{BOOK}, ch. 3")
        self.assertEqual(len(problems), 1)
        self.assertRegex(problems[0], r"pattern\.json:\d+:")

    def test_non_book_and_other_titles_ignored(self):
        self.assertEqual(self._cite(f"{BOOK} blog", kind="post"), [])
        self.assertEqual(self._cite("Some Paper"), [])


class EncodingTest(unittest.TestCase):
    def test_undecodable_prose_file_is_a_problem(self):
        tree = FakeTree({"notes/a.md": b"\xff\xfe bad", "src/b.md": b"\xff", "docs/ok.md": "fine"})
        problems = fl.check_encoding(tree)
        self.assertEqual(problems, ["notes/a.md: not valid UTF-8, not checked"])
        self.assertIn("notes/a.md: not valid UTF-8, not checked", fl.run(None, {}, tree))


class FormatLintIntegrationTest(unittest.TestCase):
    """INTEGRATION: run() on a real temp dir through DiskTree."""

    def test_run_on_real_dir(self):
        with tempfile.TemporaryDirectory() as tmp:
            write(tmp, "notes/a.md", "> quoted\n")
            self.assertEqual(len(fl.run(Path(tmp), {})), 1)


if __name__ == "__main__":
    unittest.main()
