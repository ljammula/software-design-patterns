import unittest

from helpers import site_tree
import build
from checks import site


def good_tree(**changes):
    """Fixture tree with the built docs/ committed; `changes` maps a docs/ path to replacement text."""
    tree = site_tree()
    for path, text in build.build_files(tree).items():
        tree.files[f"docs/{path}"] = text.encode()
    for path, text in changes.items():
        tree.files[f"docs/{path}"] = text.encode()
    return tree


class GoodTreeTest(unittest.TestCase):
    def test_passes(self):
        self.assertEqual(site.check(good_tree()), [])


class StaleTest(unittest.TestCase):
    def test_changed_file(self):
        problems = site.check(good_tree(**{"app.js": "// edited\n"}))
        self.assertEqual(problems, ["build: docs/ is stale (app.js (differs))"])

    def test_missing_file(self):
        tree = good_tree()
        del tree.files["docs/style.css"]
        self.assertEqual(site.check(tree), ["build: docs/ is stale (style.css (missing))"])

    def test_extra_file(self):
        self.assertEqual(site.check(good_tree(**{"extra.txt": "x"})), ["build: docs/ is stale (extra.txt (extra))"])


def page_with(snippet, head=False):
    page = build.build_files(site_tree())["index.html"]
    return page.replace("</head>", snippet + "</head>") if head else page.replace("</body>", snippet + "</body>")


class ExternalTest(unittest.TestCase):
    def external(self, **files):
        return [p for p in site.check(good_tree(**files)) if p.startswith("external:")]

    def in_page(self, snippet, head=False):
        return self.external(**{"index.html": page_with(snippet, head)})

    def test_current_docs_pass(self):
        self.assertEqual(self.external(), [])

    def test_the_real_docs_pass(self):
        from checks.tree import DiskTree
        from helpers import ROOT
        self.assertEqual(site.check(DiskTree(ROOT)), [])

    def test_anchor_href_to_https_is_allowed(self):
        self.assertEqual(self.in_page('<a href="https://example.org/">x</a>'), [])

    def test_anchor_other_attribute_is_flagged(self):
        self.assertEqual(self.in_page('<a href="#top" title="https://x.example.org/">x</a>'),
                         ['external: docs/index.html: <a title="https://x.example.org/">'])

    def test_every_other_element_attribute_is_flagged(self):
        cases = [
            '<script src="https://x.example.org/a.js"></script>', '<link rel="stylesheet" href="//x.example.org/f.css">',
            '<img src="https://x.example.org/a.png" alt="">', '<img srcset="a.png 1x, https://x.example.org/b.png 2x" alt="">',
            '<video poster="https://x.example.org/p.png"></video>', '<object data="https://x.example.org/o"></object>',
            '<embed src="https://x.example.org/e">', '<iframe src="https://x.example.org/f"></iframe>',
            '<form action="https://x.example.org/post"></form>', '<div data-x="wss://x.example.org/s"></div>',
            '<p style="background:url(//x.example.org/a.png)">x</p>', '<script src="  https://x.example.org/a.js "></script>',
        ]
        for snippet in cases:
            with self.subTest(snippet=snippet):
                self.assertEqual(len(self.in_page(snippet)), 1)

    def test_base_href(self):
        self.assertEqual(len(self.in_page('<base href="https://x.example.org/">', head=True)), 1)

    def test_meta_refresh(self):
        page = '<meta http-equiv="Refresh" content="0; url=https://x.example.org/">'
        self.assertEqual(len(self.in_page(page, head=True)), 1)
        self.assertEqual(len(self.in_page('<meta http-equiv="refresh" content="0; url=//x.example.org/">', head=True)), 1)

    def test_meta_refresh_to_a_local_page_is_fine(self):
        self.assertEqual(self.in_page('<meta http-equiv="refresh" content="5; url=other.html">', head=True), [])

    def test_svg_image_and_use(self):
        for svg in ('<svg><image href="https://x.example.org/a.png"/></svg>',
                    '<svg><use xlink:href="https://x.example.org/s.svg#a"/></svg>'):
            with self.subTest(svg=svg):
                self.assertEqual(len(self.external(**{"icon.svg": svg})), 1)

    def test_svg_namespace_declaration_is_flagged_too(self):
        self.assertEqual(len(self.external(**{"icon.svg": '<svg xmlns="http://www.w3.org/2000/svg"></svg>'})), 1)

    def test_inline_script(self):
        self.assertEqual(self.in_page('<script>fetch("data.json")</script>'), ["external: docs/index.html: fetch("])

    def test_inline_style(self):
        self.assertEqual(self.in_page("<style>@import 'a.css';</style>"), ["external: docs/index.html: @import"])

    def test_js_tokens(self):
        cases = {
            'var u = "https://x.example.org/a";': "://", "fetch('/a')": "fetch(", "new XMLHttpRequest()": "XMLHttpRequest",
            'new WebSocket("x")': "WebSocket", "new EventSource(u)": "EventSource", "navigator.sendBeacon(u)": "sendBeacon",
            'import("//x.example.org/m.js")': "import(", "import ('./m.js')": "import(",
        }
        for js, token in cases.items():
            with self.subTest(js=js):
                self.assertIn(f"external: docs/app.js: {token}", self.external(**{"app.js": js}))

    def test_regex_literal_quote_then_fetch_is_caught(self):
        js = 'var q = s.replace(/"/g, ""); fetch(u);'
        self.assertIn("external: docs/app.js: fetch(", self.external(**{"app.js": js}))

    def test_mjs_is_code(self):
        self.assertEqual(len(self.external(**{"m.mjs": "fetch(u)"})), 1)

    def test_css_tokens(self):
        cases = {"@import url(a.css);": "@import", 'a { background: url("//x.example.org/b.png"); }': "url(//",
                 "a { background: url(https://x.example.org/b.png); }": "://"}
        for css, token in cases.items():
            with self.subTest(css=css):
                self.assertIn(f"external: docs/style.css: {token}", self.external(**{"style.css": css}))

    def test_other_text_files(self):
        self.assertEqual(self.external(**{"notes.txt": "see https://x.example.org/"}), ["external: docs/notes.txt: ://"])
        self.assertEqual(self.external(**{"notes.txt": "no links here"}), [])


class RobustTest(unittest.TestCase):
    def test_ignored_file_is_not_reported(self):
        tree = good_tree()
        tree.files["docs/.DS_Store"] = b"\x00\x87\xff"
        self.assertEqual(site.check(tree), [])

    def test_undecodable_file_is_reported_once(self):
        tree = good_tree()
        tree.files["docs/blob.bin"] = b"\xff\xfe\x00"
        self.assertEqual(site.check(tree), ["build: docs/blob.bin is not text"])

    def test_undecodable_docs_file(self):
        tree = good_tree()
        tree.files["docs/blob.bin"] = b"\xff\xfe\x00"
        problems = site.check(tree)
        self.assertIn("build: docs/blob.bin is not text", problems)
        self.assertFalse([p for p in problems if p.startswith(("external:", "anchors:"))])

    def test_render_failure(self):
        tree = good_tree()
        del tree.files["src/page.html"]
        problems = site.check(tree)
        self.assertEqual(len(problems), 1)
        self.assertTrue(problems[0].startswith("build: cannot render (KeyError"), problems)

    def test_render_failure_still_scans_the_docs(self):
        tree = good_tree(**{"app.js": 'var u = "https://x.example.org/a";'})
        del tree.files["src/page.html"]
        problems = site.check(tree)
        self.assertEqual(len(problems), 2)


class AnchorTest(unittest.TestCase):
    def test_broken_anchor(self):
        page = build.build_files(site_tree())["index.html"].replace("</body>", '<a href="#nowhere">x</a></body>')
        problems = [p for p in site.check(good_tree(**{"index.html": page})) if p.startswith("anchors:")]
        self.assertEqual(problems, ["anchors: #nowhere in docs/index.html"])


if __name__ == "__main__":
    unittest.main()
