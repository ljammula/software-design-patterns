import io
import json
import tempfile
import unittest
from pathlib import Path

from helpers import site_tree
import build
from checks import disclaimer


class FakeStore:
    def __init__(self, files=None):
        self.files, self.writes, self.removed = dict(files or {}), [], []

    def existing(self):
        return {p: t.encode("utf-8") for p, t in self.files.items()}

    def write(self, path, text):
        self.files[path] = text
        self.writes.append(path)

    def remove(self, path):
        del self.files[path]
        self.removed.append(path)


def with_summary(text):
    tree = site_tree()
    p = json.loads(tree.files["patterns/alpha/pattern.json"])
    p["summary"] = text
    tree.files["patterns/alpha/pattern.json"] = json.dumps(p).encode()
    return tree


class BuildFilesTest(unittest.TestCase):
    def test_files(self):
        self.assertEqual(sorted(build.build_files(site_tree())), [".nojekyll", "app.js", "index.html", "p/alpha.html", "p/beta.html", "style.css"])

    def test_deterministic(self):
        self.assertEqual(build.build_files(site_tree()), build.build_files(site_tree()))

    def test_index_has_a_card_for_each_pattern_and_no_lesson(self):
        page = build.build_files(site_tree())["index.html"]
        for pid in ("alpha", "beta"):
            self.assertIn(f'href="p/{pid}.html" data-id="{pid}"', page)
            self.assertNotIn(f'<section class="unit" id="u-{pid}"', page)
        self.assertNotIn("#u-", page.replace('id="u-', ""))

    def test_every_pattern_page_has_its_lesson(self):
        files = build.build_files(site_tree())
        for pid in ("alpha", "beta"):
            self.assertIn(f'<section class="unit" id="u-{pid}"', files[f"p/{pid}.html"])

    def test_text_is_escaped(self):
        page = build.build_files(with_summary("<script>alert(1)</script>"))["p/alpha.html"]
        self.assertNotIn("<script>alert", page)
        self.assertIn("&lt;script&gt;alert(1)&lt;/script&gt;", page)

    def test_placeholder_in_content_is_not_expanded(self):
        page = build.build_files(with_summary("{{footer}}"))["index.html"]
        self.assertEqual(page.count('id="disclaimer"'), 1)

    def test_disclaimer_footer_is_visible_to_the_check(self):
        page = build.build_files(site_tree())["index.html"]
        self.assertTrue(disclaimer.html_has_disclaimer(page))

    def test_unstamped_book_reference_and_chapter_hidden(self):
        page = build.build_files(site_tree())["p/alpha.html"]
        self.assertIn("Book chapter: 1st ed. ch. 3", page)
        self.assertIn("1st ed., ch. 3: Storage", page)
        self.assertNotIn("2nd ed.", page)
        self.assertNotIn("Encoding", page)

    def test_confused_with_links_only_written_patterns(self):
        page = build.build_files(site_tree())["p/alpha.html"]
        self.assertIn('<a href="beta.html">beta</a>', page)
        self.assertIn("<code>gamma</code>", page)
        self.assertNotIn("gamma.html", page)

    def test_quiz_options_keep_why_in_details(self):
        page = build.build_files(site_tree())["p/alpha.html"]
        self.assertIn("<details><summary>A fixed number of tries</summary>", page)

    def test_run_block_shows_command_and_output(self):
        page = build.build_files(site_tree())["p/alpha.html"]
        self.assertIn("<code>go run ./patterns/alpha</code>", page)
        self.assertIn("setup for alpha &lt;ran&gt; &amp; done</pre>", page)

    def test_unit_has_six_steps_in_order_and_the_rail_follows_the_content(self):
        page = build.build_files(site_tree())["p/alpha.html"]
        unit = page[page.index('<section class="unit" id="u-alpha"'):]
        steps = [unit.index(f'data-step="{n}" aria-labelledby') for n in range(1, 7)]
        self.assertEqual(steps, sorted(steps))
        self.assertGreater(unit.index('<nav class="rail"'), steps[-1])

    def test_expect_is_split_into_setup_both_arms_and_conclusion(self):
        page = build.build_files(site_tree())["p/alpha.html"]
        self.assertIn('class="run setup" tabindex="0" aria-label="Setup">setup for alpha', page)
        self.assertIn('class="run arm without" tabindex="0">without the pattern\n  bad: stale</pre>', page)
        self.assertIn('class="run arm with" tabindex="0">with the pattern\n  good: fresh</pre>', page)
        self.assertIn('class="run conclusion" tabindex="0">conclusion &amp; end</pre>', page)

    def test_cards_show_the_question_and_the_lesson_asks_it(self):
        files = build.build_files(site_tree())
        self.assertNotIn("data-summary", files["index.html"])
        self.assertIn(">Does the retry ladder stop?</span>", files["index.html"])
        self.assertIn('<p class="predict-q">Does the retry ladder stop?</p>', files["p/alpha.html"])

    def test_index_data_is_slim_and_pattern_pages_keep_the_full_unit(self):
        tree = site_tree()
        files = build.build_files(tree)
        index = json.loads(files["index.html"].split('id="sdp-data">')[1].split("</script>")[0])
        page = json.loads(files["p/alpha.html"].split('id="sdp-data">')[1].split("</script>")[0])
        for unit in index["units"]:
            self.assertEqual(sorted(unit), ["aliases", "canonical", "checks", "id", "lanes", "level", "path", "predict", "problem",
                                            "summary", "title", "use_when"])
            self.assertEqual(sorted(unit["predict"]), ["question"])
        self.assertEqual([u["id"] for u in index["units"]], ["alpha", "beta"])
        full = page["units"][0]
        self.assertEqual(len(page["units"]), 1)
        for key in ("run", "pitch"):
            self.assertIn(key, full)
        self.assertIn("options", full["predict"])

    def test_script_data_cannot_end_its_element(self):
        page = build.build_files(site_tree())["index.html"]
        data = page[page.index('id="sdp-data">'):page.index('<script src="app.js">')]
        self.assertEqual(data.count("<"), 1)

    def test_one_bundled_script_with_every_library(self):
        js = build.build_files(site_tree())["app.js"]
        for name in ("Quiz", "Review", "Search", "Explain", "Predict", "Learn"):
            self.assertIn(f"window.{name} = {{", js)
        self.assertNotRegex(js, r"(?m)^\s*(import|export)\s")

    def test_only_comment_lines_naming_a_url_scheme_are_dropped(self):
        source = "a\n  // a file:// note\n// plain note\nb // keep file://\nc = `\n// inside a template\n`;\n"
        self.assertEqual(build.strip_comment_lines(source), "a\n// plain note\nb // keep file://\nc = `\n// inside a template\n`;\n")

    def test_classic_script_wraps_function_and_const_exports(self):
        out = build.classic_script("export function f() {}\nexport const X = 1;\nconst hidden = 2;\n", "Demo")
        self.assertIn("window.Demo = { f, X };", out)
        self.assertNotRegex(out, r"(?m)^export ")

    def test_classic_script_fails_on_any_other_export_form(self):
        for line in ("export default function () {}", "export { a, b };", "export class C {}", "export let n = 1;",
                     "export async function f() {}", "export * from './x.js';", "  export function indented() {}"):
            with self.subTest(line=line):
                with self.assertRaisesRegex(ValueError, "Demo: only 'export function'"):
                    build.classic_script("export function ok() {}\n" + line + "\n", "Demo")

    def test_classic_script_fails_on_an_import(self):
        with self.assertRaisesRegex(ValueError, "cannot import"):
            build.classic_script("import { a } from './a.js';\nexport function f() {}\n", "Demo")

    def test_a_dynamic_import_is_left_to_the_site_check(self):
        build.classic_script("export function f() { return import('./a.js'); }\n", "Demo")

    def test_no_patterns_still_builds(self):
        tree = site_tree()
        for p in [p for p in tree.files if p.startswith("patterns/")]:
            del tree.files[p]
        self.assertIn("No patterns are written yet", build.build_files(tree)["index.html"])


class StaleTest(unittest.TestCase):
    def test_kinds(self):
        stale = build.stale_files({"a": "1", "b": "2", "c": "3"}, {"a": b"1", "b": b"x", "z": b"9"})
        self.assertEqual(stale, [("differs", "b"), ("missing", "c"), ("extra", "z")])


class RunTest(unittest.TestCase):
    def test_write_then_check_passes(self):
        store, out = FakeStore(), io.StringIO()
        self.assertEqual(build.run([], site_tree(), store, out), 0)
        self.assertEqual(sorted(store.files), sorted(build.build_files(site_tree())))
        self.assertEqual(build.run(["--check"], site_tree(), store, io.StringIO()), 0)

    def test_check_names_missing_different_and_extra(self):
        store = FakeStore({"index.html": "old", "stray.txt": "x"})
        out = io.StringIO()
        self.assertEqual(build.run(["--check"], site_tree(), store, out), 1)
        lines = out.getvalue().splitlines()
        self.assertIn("docs/index.html: differs", lines)
        self.assertIn("docs/app.js: missing", lines)
        self.assertIn("docs/stray.txt: extra", lines)
        self.assertEqual(store.writes, [])

    def test_write_removes_extra_files(self):
        store = FakeStore({"stray.txt": "x"})
        build.run([], site_tree(), store, io.StringIO())
        self.assertEqual(store.removed, ["stray.txt"])

    def test_write_reports_removals(self):
        store, out = FakeStore({"stray.txt": "x"}), io.StringIO()
        build.run([], site_tree(), store, out)
        self.assertIn("removed docs/stray.txt", out.getvalue().splitlines())
        self.assertIn("wrote docs/index.html", out.getvalue().splitlines())


class DiskDocsTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        (self.root / ".gitignore").write_text("__pycache__/\n.DS_Store\n/bin/\n*.pyc\n", encoding="utf-8")
        self.docs = self.root / "docs"
        self.docs.mkdir()

    def test_binary_ignored_file_is_not_seen(self):
        (self.docs / ".DS_Store").write_bytes(b"\x00\x87\xff\xfe")
        self.assertEqual(build.DiskDocs(self.root).existing(), {})
        self.assertEqual(build.run(["--check"], site_tree(), build.DiskDocs(self.root), io.StringIO()), 1)
        out = io.StringIO()
        build.run(["--check"], site_tree(), build.DiskDocs(self.root), out)
        self.assertNotIn(".DS_Store", out.getvalue())

    def test_ignored_file_survives_the_writer(self):
        (self.docs / ".DS_Store").write_bytes(b"\x00\xff")
        build.run([], site_tree(), build.DiskDocs(self.root), io.StringIO())
        self.assertTrue((self.docs / ".DS_Store").exists())
        self.assertEqual(build.run(["--check"], site_tree(), build.DiskDocs(self.root), io.StringIO()), 0)

    def test_gitignore_is_not_consulted(self):
        (self.root / ".gitignore").write_text("*.log\n", encoding="utf-8")
        (self.docs / "x.log").write_text("x")
        out = io.StringIO()
        self.assertEqual(build.run(["--check"], site_tree(), build.DiskDocs(self.root), out), 1)
        self.assertIn("docs/x.log: extra", out.getvalue())

    def test_ignored_names_constant(self):
        self.assertEqual(build.IGNORED_NAMES, {".DS_Store"})
        self.assertTrue(build.is_ignored("a/b/.DS_Store"))

    def test_undecodable_file_is_extra(self):
        (self.docs / "blob.bin").write_bytes(b"\xff\xfe\x00")
        out = io.StringIO()
        self.assertEqual(build.run(["--check"], site_tree(), build.DiskDocs(self.root), out), 1)
        self.assertIn("docs/blob.bin: extra", out.getvalue())

    def test_differing_bytes_are_detected(self):
        build.run([], site_tree(), build.DiskDocs(self.root), io.StringIO())
        (self.docs / "app.js").write_bytes(b"\xff")
        out = io.StringIO()
        build.run(["--check"], site_tree(), build.DiskDocs(self.root), out)
        self.assertIn("docs/app.js: differs", out.getvalue())

    def test_removal_prunes_empty_directories(self):
        (self.docs / "old" / "deep").mkdir(parents=True)
        (self.docs / "old" / "deep" / "x.txt").write_text("x")
        out = io.StringIO()
        build.run([], site_tree(), build.DiskDocs(self.root), out)
        self.assertIn("removed docs/old/deep/x.txt", out.getvalue())
        self.assertFalse((self.docs / "old").exists())
        self.assertTrue((self.docs / "index.html").exists())

    def test_removal_keeps_a_directory_that_still_has_files(self):
        (self.docs / "old").mkdir()
        (self.docs / "old" / "x.txt").write_text("x")
        (self.docs / "old" / ".DS_Store").write_bytes(b"\x00")
        build.run([], site_tree(), build.DiskDocs(self.root), io.StringIO())
        self.assertTrue((self.docs / "old" / ".DS_Store").exists())


if __name__ == "__main__":
    unittest.main()
