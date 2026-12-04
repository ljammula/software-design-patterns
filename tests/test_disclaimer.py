import tempfile
import unittest

from helpers import FakeTree, write
from checks import disclaimer

LINE = "Independent of the authors and O'Reilly; no book text is reproduced here."
README = {"README.md": f"Intro.\n\n{LINE}\n"}


def page(inner):
    return f"<html><head><title>x</title></head><body><main>q</main>{inner}</body></html>"


FOOTER = page(f'<footer id="disclaimer">{LINE}</footer>')


class ReadmeTest(unittest.TestCase):
    def test_readme_with_line_passes(self):
        self.assertEqual(disclaimer.check(FakeTree(README)), [])

    def test_missing_readme_fails(self):
        self.assertEqual(disclaimer.check(FakeTree({})), ["README.md is missing"])

    def test_readme_without_line_fails(self):
        self.assertEqual(len(disclaimer.check(FakeTree({"README.md": "Intro only."}))), 1)

    def test_readme_line_must_start_with_the_text(self):
        tree = FakeTree({"README.md": f"We are not: {LINE}"})
        self.assertEqual(len(disclaimer.check(tree)), 1)

    def test_near_misses_fail(self):
        for text in ("Independent of the authors and OReilly", "independent of the authors and O'Reilly"):
            self.assertEqual(len(disclaimer.check(FakeTree({"README.md": text}))), 1, text)

    def test_readme_line_in_code_fence_fails_bom_passes(self):
        self.assertEqual(len(disclaimer.check(FakeTree({"README.md": f"```\n{LINE}\n```\n"}))), 1)
        self.assertEqual(disclaimer.check(FakeTree({"README.md": "\ufeff" + LINE})), [])

    def test_undecodable_readme_is_a_problem(self):
        problems = disclaimer.check(FakeTree({"README.md": b"\xff\xfe" + LINE.encode("utf-16-le")}))
        self.assertIn("not valid UTF-8", problems[0])


class PageTest(unittest.TestCase):
    def tree(self, pages):
        return FakeTree({**README, **pages})

    def test_visible_footer_passes(self):
        self.assertEqual(disclaimer.check(self.tree({"docs/index.html": FOOTER, "docs/p/x.html": FOOTER})), [])

    def test_escaped_and_typographic_apostrophes_pass(self):
        for apostrophe in ("&#x27;", "&#39;", "’", "&rsquo;"):
            text = page(f'<footer id="disclaimer">{LINE.replace(chr(39), apostrophe)}</footer>')
            self.assertEqual(disclaimer.check(self.tree({"docs/index.html": text})), [], apostrophe)

    def test_hidden_commented_or_scripted_line_fails(self):
        for inner in (
            f'<!-- <footer id="disclaimer">{LINE}</footer> -->',
            f'<footer id="disclaimer" hidden>{LINE}</footer>',
            f'<script><footer id="disclaimer">{LINE}</footer></script>',
            f"<p>{LINE}</p>",
        ):
            self.assertEqual(len(disclaimer.check(self.tree({"docs/index.html": page(inner)}))), 1, inner)

    def test_docs_without_index_fails(self):
        problems = disclaimer.check(self.tree({"docs/style.css": "x"}))
        self.assertEqual(problems, ["docs/index.html is missing"])

    def test_htm_in_docs_checked_html_outside_docs_ignored(self):
        problems = disclaimer.check(self.tree({"docs/index.html": FOOTER, "docs/a.HTM": page("<p>x</p>"),
                                               "tests/fixtures/x.html": "<p>fixture</p>"}))
        self.assertEqual(problems, ["docs/a.HTM: no visible line with \"Independent of the authors and O'Reilly\""])

    def test_void_tag_inside_footer_does_not_capture_later_text(self):
        inner = f'<footer id="disclaimer">Legal<br><img src="x"></footer><p>{LINE}</p>'
        self.assertEqual(len(disclaimer.check(self.tree({"docs/index.html": page(inner)}))), 1)

    def test_hidden_ancestor_or_style_fails(self):
        for inner in (
            f'<div hidden><footer id="disclaimer">{LINE}</footer></div>',
            f'<div style="display: none"><footer id="disclaimer">{LINE}</footer></div>',
            f'<footer id="disclaimer" aria-hidden="true">{LINE}</footer>',
            f'<noscript><footer id="disclaimer">{LINE}</footer></noscript>',
        ):
            self.assertEqual(len(disclaimer.check(self.tree({"docs/index.html": page(inner)}))), 1, inner)

    def test_wrapped_and_nbsp_text_passes(self):
        for text in (LINE.replace(" and ", "\n   and "), LINE.replace("the authors", "the&nbsp;authors")):
            html_page = page(f'<footer id="disclaimer"><span>{text}</span></footer>')
            self.assertEqual(disclaimer.check(self.tree({"docs/index.html": html_page})), [], text)

    def test_double_escaped_apostrophe_fails(self):
        html_page = page(f'<footer id="disclaimer">{LINE.replace(chr(39), "&amp;#39;")}</footer>')
        self.assertEqual(len(disclaimer.check(self.tree({"docs/index.html": html_page}))), 1)

    def test_unclosed_footer_and_missing_head_end_pass(self):
        for text in (f'<body><footer id="disclaimer">{LINE}',
                     f'<html><head><title>x</title><body><footer id="disclaimer">{LINE}</footer></body></html>'):
            self.assertEqual(disclaimer.check(self.tree({"docs/index.html": text})), [], text)

    def test_tree_error_propagates(self):
        class Broken:
            def paths(self):
                raise RuntimeError("git failed")

        with self.assertRaises(RuntimeError):
            disclaimer.check(Broken())


class IntegrationTest(unittest.TestCase):
    def test_real_dir_with_bad_page(self):
        with tempfile.TemporaryDirectory() as d:
            write(d, "README.md", LINE)
            write(d, "docs/index.html", page("<p>no footer</p>"))
            self.assertEqual(len(disclaimer.run(d, {})), 1)


if __name__ == "__main__":
    unittest.main()
