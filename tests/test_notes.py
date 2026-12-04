import json
import unittest

from helpers import FakeTree
import notes
import render_notes
from checks import notes as notes_check

NOTE = """---
title: A lesson
date: 2026-12-01
related: alpha, beta, alpha
ref: Paper one | https://example.org/one
ref: Paper two | https://example.org/two
unverified: Paper two
---
First paragraph
continues here.

- a bullet
- another

Last paragraph.
"""
CARD = {"question": "q?", "options": [{"text": "a", "correct": True, "why": "w"}, {"text": "b", "correct": False, "why": "w"}]}


def tree(files):
    return FakeTree(files)


class ParseTest(unittest.TestCase):
    def test_a_note_is_parsed(self):
        n = notes.parse_note("lesson", NOTE)
        self.assertEqual(n["title"], "A lesson")
        self.assertEqual(n["related"], ["alpha", "beta"])
        self.assertEqual([r["title"] for r in n["refs"]], ["Paper one", "Paper two"])
        self.assertEqual(n["unverified"], ["Paper two"])
        self.assertEqual([b["kind"] for b in n["blocks"]], ["p", "ul", "p"])
        self.assertEqual(n["blocks"][0]["text"], "First paragraph continues here.")

    def test_each_problem_names_the_file(self):
        bad = {
            "no front matter": "hello",
            "unclosed": "---\ntitle: t\n",
            "missing title": "---\ndate: 2026-12-01\n---\nx",
            "bad date": "---\ntitle: t\ndate: 2026-13-01\n---\nx",
            "unknown key": "---\ntitle: t\ndate: 2026-12-01\nauthor: me\n---\nx",
            "http ref": "---\ntitle: t\ndate: 2026-12-01\nref: P | http://x.org\n---\nx",
            "unverified without ref": "---\ntitle: t\ndate: 2026-12-01\nunverified: Nope\n---\nx",
        }
        for name, text in bad.items():
            with self.subTest(name):
                with self.assertRaises(notes.NoteError) as ctx:
                    notes.parse_note("n", text)
                self.assertTrue(str(ctx.exception).startswith("notes/n.md: "))

    def test_notes_load_newest_first_then_by_id(self):
        def note(date):
            return f"---\ntitle: t\ndate: {date}\n---\nx"
        t = tree({"notes/b.md": note("2026-12-01"), "notes/a.md": note("2026-12-01"), "notes/c.md": note("2026-12-03")})
        self.assertEqual([n["id"] for n in notes.load_notes(t)], ["c", "a", "b"])

    def test_checks_file_joins_its_note(self):
        t = tree({"notes/n.md": NOTE, "notes/n.checks.json": json.dumps([CARD])})
        self.assertEqual(notes.load_notes(t)[0]["checks"], [CARD])

    def test_a_bad_checks_file_is_a_note_error(self):
        with self.assertRaises(notes.NoteError):
            notes.load_notes(tree({"notes/n.md": NOTE, "notes/n.checks.json": "{"}))

    def test_safe_loader_returns_nothing_for_a_bad_file(self):
        self.assertEqual(notes.load_notes_safe(tree({"notes/n.md": "x"})), [])


class RenderTest(unittest.TestCase):
    def test_band_is_empty_without_notes(self):
        self.assertEqual(render_notes.render_notes([], set()), "")

    def test_band_marks_unverified_and_links_only_written_patterns(self):
        html = render_notes.render_notes([notes.parse_note("lesson", NOTE)], {"alpha"})
        self.assertIn('id="n-lesson"', html)
        self.assertIn('href="#u-alpha"', html)
        self.assertNotIn("#u-beta", html)
        self.assertEqual(html.count("[unverified]"), 1)
        self.assertIn('href="https://example.org/two"', html)

    def test_text_is_escaped(self):
        n = notes.parse_note("n", "---\ntitle: a <b>\ndate: 2026-12-01\n---\nx & y")
        html = render_notes.render_notes([n], set())
        self.assertIn("a &lt;b&gt;", html)
        self.assertIn("x &amp; y", html)

    def test_payload_has_only_notes_with_cards(self):
        with_cards = notes.parse_note("n", NOTE, json.dumps([CARD]))
        self.assertEqual(render_notes.notes_payload([with_cards, notes.parse_note("m", NOTE)]),
                         [{"id": "n", "title": "A lesson", "checks": [CARD]}])


class CheckTest(unittest.TestCase):
    PATTERN = {"patterns/alpha/pattern.json": "{}"}

    def run_check(self, files):
        return notes_check.check_tree(tree({**self.PATTERN, **files}))

    def test_a_good_note_passes(self):
        self.assertEqual(self.run_check({"notes/n.md": NOTE.replace("alpha, beta, alpha", "alpha"),
                                         "notes/n.checks.json": json.dumps([CARD])}), [])

    def test_unknown_related_pattern(self):
        self.assertEqual(self.run_check({"notes/n.md": NOTE}), ["notes/n.md: related unknown pattern beta"])

    def test_stray_checks_file(self):
        self.assertEqual(self.run_check({"notes/x.checks.json": "[]"}), ["notes/x.checks.json: no matching x.md"])

    def test_bad_card_and_bad_note_are_reported(self):
        bad = dict(CARD, options=[{"text": "a", "why": "w"}])
        found = self.run_check({"notes/n.md": NOTE.replace("alpha, beta, alpha", "alpha"),
                                "notes/n.checks.json": json.dumps([bad]), "notes/m.md": "nope"})
        self.assertTrue(any("fewer than 2 options" in p or "correct options" in p for p in found))
        self.assertIn("notes/m.md: must start with a --- front matter line", found)


if __name__ == "__main__":
    unittest.main()
