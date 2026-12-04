import contextlib
import io
import json
import random
import tempfile
import unittest
from pathlib import Path

from helpers import FakeTree, write
import overlap
import stamp_hash

SYLLABLES = ["ba", "ko", "ri", "tu", "mel", "zan", "fi", "dro", "ex", "qua", "lin", "vo"]


def made_up_words(count, seed):
    """Nonsense words generated here, so no real text is involved."""
    rng = random.Random(seed)
    return ["".join(rng.choice(SYLLABLES) for _ in range(3)) + str(i) for i in range(count)]


BOOK_WORDS = made_up_words(60, 1)
BOOK = " ".join(BOOK_WORDS)
KNOWN = overlap.book_runs(BOOK)
RUN = BOOK_WORDS[10:18]  # eight words shared with the book


def scan(files):
    return overlap.scan(FakeTree(files), KNOWN)[0]


class TokensTest(unittest.TestCase):
    def words(self, text):
        return [w for w, _ in overlap.tokens(text)]

    def test_case_punctuation_quotes_and_dashes_are_folded(self):
        self.assertEqual(self.words("Don\u2019t STOP\u2014go, now!"), ["dont", "stop", "go", "now"])

    def test_hyphenated_line_break_joins_the_word(self):
        self.assertEqual(self.words("a consen-\nsus b"), ["a", "consensus", "b"])

    def test_hyphen_inside_a_line_separates_words(self):
        self.assertEqual(self.words("read-only copy"), ["read", "only", "copy"])

    def test_lines_are_counted_from_one_and_joined_word_keeps_its_first_line(self):
        self.assertEqual(overlap.tokens("aa\nbb-\ncc dd"), [("aa", 1), ("bbcc", 2), ("dd", 3)])


class ScanTest(unittest.TestCase):
    def test_a_shared_run_is_reported_with_file_line_and_hash_only(self):
        text = "intro line\n" + " ".join(RUN).upper() + "\n"
        found = scan({"README.md": text})
        self.assertEqual(len(found), 1)
        path_line, digest = found[0].split(" ")
        self.assertEqual(path_line, "README.md:2")
        self.assertRegex(digest, r"^[0-9a-f]{12}$")
        self.assertNotIn(RUN[0], found[0])

    def test_wrapped_and_repunctuated_text_still_matches(self):
        wrapped = ", ".join(RUN[:4]) + "\n" + "; ".join(RUN[4:]) + "."
        self.assertEqual(len(scan({"notes/a.md": wrapped})), 1)

    def test_seven_shared_words_are_not_a_run(self):
        self.assertEqual(scan({"README.md": " ".join(RUN[:7])}), [])

    def test_one_long_overlap_is_one_finding(self):
        self.assertEqual(len(scan({"AGENTS.md": " ".join(BOOK_WORDS[20:40])})), 1)

    def test_two_separate_overlaps_are_two_findings(self):
        text = " ".join(RUN) + " unrelated words fill the gap here now " + " ".join(BOOK_WORDS[30:38])
        self.assertEqual(len(scan({"README.md": text})), 2)

    def test_pattern_json_strings_are_scanned_each_alone(self):
        pattern = {"summary": "x " + " ".join(RUN), "nested": {"list": ["fine", " ".join(RUN[:4])]}}
        raw = json.dumps(pattern, indent=1)
        found = scan({"patterns/p/pattern.json": raw})
        self.assertEqual(len(found), 1)
        self.assertTrue(found[0].startswith("patterns/p/pattern.json:"))

    def test_words_split_across_two_json_strings_are_not_joined(self):
        pattern = {"a": " ".join(RUN[:4]), "b": " ".join(RUN[4:])}
        self.assertEqual(scan({"patterns/p/pattern.json": json.dumps(pattern)}), [])

    def test_glossary_json_is_scanned(self):
        self.assertEqual(len(scan({"glossary.json": json.dumps({"t": {"definition": " ".join(RUN)}})})), 1)

    def test_go_comment_and_string_literal_are_scanned_but_code_is_not(self):
        source = "package x\n\n// " + " ".join(RUN[:4]) + "\n// " + " ".join(RUN[4:]) + "\nvar a = 1\n"
        found = scan({"patterns/p/example.go": source})
        self.assertEqual(found[0].split(" ")[0], "patterns/p/example.go:3")
        literal = 'package x\n\nvar s = "' + " ".join(RUN) + '\\n"\n'
        self.assertEqual(len(scan({"sim/s.go": literal})), 1)
        self.assertEqual(scan({"sim/c.go": "package x\n" + "\n".join(RUN)}), [])

    def test_a_slash_pair_inside_a_string_does_not_start_a_comment(self):
        source = 'package x\n\nvar u = "a//b"\n// ' + " ".join(RUN) + "\n"
        self.assertEqual(scan({"patterns/p/m.go": source})[0].split(" ")[0], "patterns/p/m.go:4")

    def test_html_visible_text_is_scanned_across_inline_tags_but_not_script(self):
        page = "<html><body>\n<p>" + " ".join(RUN[:3]) + " <a href='#x'>" + " ".join(RUN[3:]) + "</a></p>\n</body></html>"
        found = scan({"docs/index.html": page})
        self.assertEqual(found[0].split(" ")[0], "docs/index.html:2")
        script = "<script>var s = '" + " ".join(RUN) + "';</script><style>/* " + " ".join(RUN) + " */</style>"
        self.assertEqual(scan({"docs/p/a.html": script}), [])

    def test_other_files_are_not_prose(self):
        self.assertEqual(scan({"tests/x.py": " ".join(RUN), "plans/plan.md": " ".join(RUN)}), [])


TITLE = " ".join(BOOK_WORDS[40:50])  # a cited title: ten words, all in the book
CITED = {"references": [{"title": TITLE, "kind": "paper"}], "origin": {"title": "Other"}}


class CitationTest(unittest.TestCase):
    def test_a_run_inside_a_cited_title_is_skipped_and_counted(self):
        found, skipped = overlap.scan(FakeTree({"patterns/p/pattern.json": json.dumps(CITED)}), KNOWN)
        self.assertEqual((found, skipped), ([], 3))

    def test_the_same_run_in_a_summary_is_still_flagged(self):
        pattern = dict(CITED, summary="Plain prose. " + TITLE + " more prose")
        found, skipped = overlap.scan(FakeTree({"patterns/p/pattern.json": json.dumps(pattern)}), KNOWN)
        self.assertEqual(len(found), 1)
        self.assertTrue(found[0].startswith("patterns/p/pattern.json:"))
        self.assertEqual(skipped, 3)

    def test_a_run_spanning_a_title_and_prose_is_flagged(self):
        pattern = dict(CITED, summary=" ".join(BOOK_WORDS[36:44]))
        found, _ = overlap.scan(FakeTree({"patterns/p/pattern.json": json.dumps(pattern)}), KNOWN)
        self.assertEqual(len(found), 1)

    def test_origin_and_catalogue_and_note_titles_are_cited(self):
        files = {
            "patterns/p/pattern.json": json.dumps({"origin": {"title": TITLE}}),
            "catalogue.json": json.dumps({"patterns": [{"origin": {"title": TITLE}}]}),
            "notes/n.md": "---\ntitle: t\ndate: 2026-12-01\nref: " + TITLE + " | https://x.example/\nunverified: " + TITLE + "\n---\nbody\n",
        }
        self.assertEqual(overlap.scan(FakeTree(files), KNOWN), ([], 9))

    def test_a_note_body_copy_of_a_title_is_flagged(self):
        note = "---\ntitle: t\ndate: 2026-12-01\nref: " + TITLE + " | https://x.example/\n---\n" + TITLE + "\n"
        found, skipped = overlap.scan(FakeTree({"notes/n.md": note}), KNOWN)
        self.assertEqual((len(found), skipped), (1, 3))
        self.assertTrue(found[0].startswith("notes/n.md:6"))

    def test_a_rendered_title_in_docs_is_skipped_but_prose_there_is_flagged(self):
        files = {"patterns/p/pattern.json": json.dumps(CITED),
                 "docs/p/p.html": "<p>Origin: " + TITLE + ", 1999</p><p>" + " ".join(RUN) + "</p>"}
        found, skipped = overlap.scan(FakeTree(files), KNOWN)
        self.assertEqual(len(found), 1)
        self.assertEqual(skipped, 6)

    def test_a_title_shorter_than_eight_words_exempts_nothing(self):
        pattern = {"references": [{"title": " ".join(RUN[:5])}], "summary": " ".join(RUN)}
        found, skipped = overlap.scan(FakeTree({"patterns/p/pattern.json": json.dumps(pattern)}), KNOWN)
        self.assertEqual((len(found), skipped), (1, 0))

    def test_main_prints_the_skipped_count_on_its_own_line(self):
        with tempfile.TemporaryDirectory() as root, tempfile.TemporaryDirectory() as other:
            write(root, "patterns/p/pattern.json", json.dumps(CITED))
            book = str(write(other, "book.txt", BOOK))
            code, out, _ = run_main([book, root])
        self.assertEqual(code, 0)
        self.assertIn("0 shared run(s) of 8 words", out)
        self.assertIn("3 shared run(s) skipped as inside a cited title", out)


class BookPathTest(unittest.TestCase):
    def test_a_book_file_inside_the_repo_is_refused(self):
        with tempfile.TemporaryDirectory() as root:
            inside = write(root, "docs/book.txt", BOOK)
            with self.assertRaises(overlap.OverlapError):
                overlap.read_book(inside, root)

    def test_a_book_file_outside_the_repo_is_read(self):
        with tempfile.TemporaryDirectory() as root, tempfile.TemporaryDirectory() as other:
            outside = write(other, "book.txt", BOOK)
            self.assertEqual(overlap.read_book(outside, root), BOOK)

    def test_a_missing_file_is_an_error(self):
        with tempfile.TemporaryDirectory() as root:
            with self.assertRaises(overlap.OverlapError):
                overlap.read_book(Path(root).parent / "no-such-book.txt", root)


def pattern_json(summary):
    return json.dumps({"id": "p", "summary": summary, "problem": "q"}, indent=1, ensure_ascii=False) + "\n"


def run_main(args):
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        code = overlap.main(["overlap.py"] + args, today="2026-12-04")
    return code, out.getvalue(), err.getvalue()


class MainTest(unittest.TestCase):
    def setUp(self):
        self.root, self.other = tempfile.TemporaryDirectory(), tempfile.TemporaryDirectory()
        self.book = str(write(self.other.name, "book.txt", BOOK))

    def tearDown(self):
        self.root.cleanup()
        self.other.cleanup()

    def test_a_shared_run_exits_1_prints_no_words_and_stamps_nothing(self):
        write(self.root.name, "patterns/p/pattern.json", pattern_json(" ".join(RUN)))
        code, out, _ = run_main([self.book, "--stamp", "--source", "own copy", self.root.name])
        self.assertEqual(code, 1)
        self.assertIn("1 shared run(s)", out)
        self.assertNotIn(RUN[3], out)
        self.assertNotIn("overlap_checked", (Path(self.root.name) / "patterns/p/pattern.json").read_text())

    def test_a_clean_run_without_stamp_writes_nothing(self):
        path = write(self.root.name, "patterns/p/pattern.json", pattern_json("fresh prose"))
        before = path.read_text()
        code, out, _ = run_main([self.book, self.root.name])
        self.assertEqual((code, path.read_text()), (0, before))
        self.assertIn("0 shared run(s)", out)

    def test_a_clean_run_with_stamp_writes_the_current_prose_hash_and_source(self):
        path = write(self.root.name, "patterns/p/pattern.json", pattern_json("fresh prose"))
        code, _, _ = run_main([self.book, "--stamp", "--source", "owner copy", self.root.name])
        stamped = json.loads(path.read_text())
        self.assertEqual(code, 0)
        self.assertEqual(stamped["overlap_checked"], {
            "date": "2026-12-04", "source": "owner copy", "hash": stamp_hash.prose_hash(stamped)})

    def test_stamp_needs_a_source(self):
        code, _, err = run_main([self.book, "--stamp", self.root.name])
        self.assertEqual(code, 2)
        self.assertIn("--source", err)

    def test_a_book_inside_the_repo_exits_2(self):
        inside = write(self.root.name, "book.txt", BOOK)
        code, _, err = run_main([str(inside), self.root.name])
        self.assertEqual(code, 2)
        self.assertIn("outside the repo", err)


if __name__ == "__main__":
    unittest.main()


class AuthorListTest(unittest.TestCase):
    def test_origin_author_list_is_cited(self):
        authors = "Ada Lovelace, Grace Hopper, Barbara Liskov and Frances Allen Smith"
        data = {"origin": {"title": "T", "authors": authors}, "references": []}
        self.assertIn(authors, overlap.pattern_titles(data))

    def test_catalogue_origin_authors_are_cited(self):
        rows = {"patterns": [{"id": "x", "origin": {"title": "A paper title", "authors": "Some Author and Another One"}}]}
        self.assertIn("Some Author and Another One", overlap.catalogue_titles(rows))
