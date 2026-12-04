import json
import unittest

from helpers import site_tree
import build
import render_paths as rp
from render_pages import render_pattern_page
from checks import disclaimer, site

ROWS = [
    {"id": "alpha", "title": "Alpha retry", "status": "written", "path": "one", "level": 2,
     "origin": {"title": "An origin", "authors": "X", "year": 1999}},
    {"id": "later", "title": "Later idea", "status": "planned", "path": "one", "level": 3, "origin_checked": False,
     "origin": {"title": "A later source", "authors": "Y", "year": 2012}},
    {"id": "first", "title": "First idea", "status": "planned", "path": "two", "level": 1, "origin_checked": False,
     "origin": {"title": "Old source", "authors": "Z", "year": 1980}},
]
PATHS = [
    {"id": "one", "title": "Path one", "summary": "The first path.", "patterns": ["alpha", "later"]},
    {"id": "two", "title": "Path two", "summary": "The second path.", "patterns": ["first"]},
]


def plan_tree():
    tree = site_tree()
    tree.files["catalogue.json"] = json.dumps({"patterns": ROWS}).encode()
    tree.files["paths.json"] = json.dumps({"paths": PATHS}).encode()
    return tree


class MinutesTest(unittest.TestCase):
    def test_words_at_200_a_minute_rounded_up_plus_two_a_step(self):
        self.assertEqual(rp.minutes({"summary": " ".join(["w"] * 201)}), 2 + 12)
        self.assertEqual(rp.minutes({"summary": "w"}), 1 + 12)
        self.assertEqual(rp.minutes({}), 12)

    def test_deep_dive_words_count(self):
        self.assertEqual(rp.minutes({"deep_dive": [{"point": " ".join(["w"] * 100), "why": " ".join(["w"] * 101)}]}), 2 + 12)


class BandsTest(unittest.TestCase):
    def setUp(self):
        self.page = build.build_files(plan_tree())["index.html"]

    def test_paths_band_links_written_and_greys_planned(self):
        self.assertIn('id="paths"', self.page)
        self.assertIn('<li class="path-item written" data-id="alpha"><a href="#u-alpha">Alpha retry</a>', self.page)
        self.assertIn('<li class="path-item planned" data-id="later">', self.page)
        self.assertIn("about ", self.page)

    def test_coverage_counts_and_groups(self):
        self.assertIn("1 of 3 written", self.page)
        self.assertIn("A later source, 2012 (not yet checked)", self.page)
        self.assertIn('<th colspan="4" scope="colgroup">Path two</th>', self.page)

    def test_start_link_falls_back_to_paths_without_a_level_one_pattern(self):
        self.assertIn('class="start-link" href="#paths"', self.page)

    def test_start_link_targets_the_first_level_one_written_pattern(self):
        rows = json.loads(json.dumps(ROWS))
        rows[0]["level"] = 1
        link = rp.render_start_link(PATHS, rows, [{"id": "alpha"}])
        self.assertIn('href="#u-alpha"', link)

    def test_no_plan_files_no_bands(self):
        page = build.build_files(site_tree())["index.html"]
        self.assertNotIn('id="paths"', page)
        self.assertNotIn("start-link", page)

    def test_planned_titles_reach_the_search_data(self):
        self.assertIn('"planned": [{"id": "later"', self.page)
        self.assertNotIn('{"id": "alpha", "title": "Alpha retry", "path"', self.page)

    def test_built_site_passes_the_site_and_disclaimer_checks(self):
        files = build.build_files(plan_tree())
        tree = plan_tree()
        tree.files.update({f"docs/{p}": t.encode() for p, t in files.items()})
        self.assertEqual(site.check(tree), [])
        self.assertTrue(all(disclaimer.html_has_disclaimer(t) for p, t in files.items() if p.endswith(".html")))


class PatternPageTest(unittest.TestCase):
    def setUp(self):
        self.files = build.build_files(plan_tree())
        self.page = self.files["p/alpha.html"]

    def test_one_page_per_written_pattern(self):
        self.assertIn("p/alpha.html", self.files)
        self.assertNotIn("p/later.html", self.files)

    def test_head_has_title_and_share_meta_without_urls_or_images(self):
        self.assertIn("<title>Alpha retry - Data-system design patterns</title>", self.page)
        self.assertIn('property="og:title"', self.page)
        self.assertIn('name="twitter:card" content="summary"', self.page)
        for banned in ("og:image", "og:url", "<script"):
            self.assertNotIn(banned, self.page)
        self.assertNotIn("://", "".join(line for line in self.page.splitlines() if line.startswith("<meta")))

    def test_links_back_and_uses_relative_style(self):
        self.assertIn('href="../index.html#u-alpha"', self.page)
        self.assertIn('href="../style.css"', self.page)

    def test_body_has_the_recorded_run_and_the_disclaimer(self):
        self.assertIn('class="run arm without"', self.page)
        self.assertIn("Use when", self.page)
        self.assertTrue(disclaimer.html_has_disclaimer(self.page))

    def test_text_is_escaped(self):
        tree = plan_tree()
        p = json.loads(tree.files["patterns/alpha/pattern.json"])
        p["problem"] = "<b>x</b>"
        page = render_pattern_page(p, {"alpha"}, build.render_footer())
        self.assertIn("&lt;b&gt;x&lt;/b&gt;", page)


if __name__ == "__main__":
    unittest.main()
