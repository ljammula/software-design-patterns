import copy
import json
import unittest

from helpers import FakeTree, site_tree
import build
import render_levels
from checks import levels, patterns
from test_patterns import good, tree_of

GLOSSARY = {
    "replica": {"definition": "One machine holding a copy.", "see": ["demo"]},
    "quorum": {"definition": "A group whose answer counts.", "see": ["demo"]},
}
JARGON = "replica\nquorum\nlatency\n"


def vocab_files(glossary=GLOSSARY, jargon=JARGON):
    return {"glossary.json": json.dumps(glossary), "jargon.txt": jargon}


def problems_with(mutate, glossary=GLOSSARY, jargon=JARGON):
    p = good()
    p["terms"] = list(glossary)
    p["deep_dive"][1]["why"] = " ".join(glossary)
    mutate(p)
    return patterns.check_tree(tree_of(p, extra=vocab_files(glossary, jargon)))


class ReadabilityHeuristicTest(unittest.TestCase):
    def test_syllables_of_known_words(self):
        counts = {"cat": 1, "copy": 2, "replica": 3, "make": 1, "table": 2, "replication": 4, "the": 1, "eye": 1}
        for word, want in counts.items():
            with self.subTest(word=word):
                self.assertEqual(levels.syllables(word), want)

    def test_sentence_average_of_fixed_text(self):
        self.assertEqual(levels.sentence_count("One two three. Four five? Six!"), 3)
        self.assertEqual(levels.average_sentence_words("One two three. Four five? Six!"), 2.0)
        self.assertEqual(levels.average_sentence_words(""), 0.0)

    def test_term_matching_allows_endings_only(self):
        self.assertTrue(levels.uses("Three replicas.", "replica"))
        self.assertTrue(levels.uses("It was Acknowledged.", "acknowledge"))
        self.assertFalse(levels.uses("A replication log.", "replica"))
        self.assertTrue(levels.uses("a Sloppy  quorum", "sloppy quorum"))

    def test_term_matching_covers_ing_and_ies_inflections(self):
        self.assertTrue(levels.uses("Still acknowledging it.", "acknowledge"))
        self.assertTrue(levels.uses("High latencies hurt.", "latency"))
        self.assertTrue(levels.uses("It was replicated, a replicating step.", "replicate"))
        self.assertTrue(levels.uses("Sloppy quorums.", "sloppy quorum"))
        self.assertFalse(levels.uses("A latent fault.", "latency"))
        self.assertFalse(levels.uses("Acknowledgingly.", "acknowledge"))

    def test_term_matching_covers_a_doubled_final_consonant(self):
        for text in ("It committed.", "Committing now.", "A commit.", "Two commits."):
            self.assertTrue(levels.uses(text, "commit"), text)
        self.assertFalse(levels.uses("A committee.", "commit"))

    def test_valid_level_is_a_plain_int_from_1_to_3(self):
        for good_value in (1, 2, 3):
            self.assertTrue(levels.valid_level(good_value))
        for bad in (0, 4, True, False, 2.0, "2", None, [2]):
            self.assertFalse(levels.valid_level(bad), repr(bad))

    def test_hyphenated_words_are_checked_part_by_part(self):
        self.assertEqual(levels.long_words("The read-your-writes rule and re-re-re-re-re.", {}), [])
        self.assertEqual(levels.long_words("A well-incomprehensibility.", {}), ["well-incomprehensibility"])

    def test_long_words_skip_glossary_terms(self):
        self.assertEqual(levels.long_words("Use an incomprehensibility here.", {}), ["incomprehensibility"])
        self.assertEqual(levels.long_words("The linearizability rule.", {"linearizability": {}}), [])


class PlainFieldsTest(unittest.TestCase):
    def test_good_pattern_with_vocabulary_passes(self):
        self.assertEqual(problems_with(lambda p: p.update(plain="Keep a replica. Ask a quorum.")), [])

    def test_long_sentences_fail(self):
        text = " ".join(["word"] * 25) + "."
        self.assertTrue(any("words a sentence" in x for x in problems_with(lambda p: p.update(plain=text))))

    def test_long_word_that_is_not_a_term_fails(self):
        out = problems_with(lambda p: p.update(everyday="This is incomprehensibility."))
        self.assertTrue(any("incomprehensibility" in x for x in out))

    def test_jargon_outside_the_glossary_fails(self):
        out = problems_with(lambda p: p.update(plain="Lower the latency."))
        self.assertTrue(any("'latency'" in x and "not in glossary.json" in x for x in out))

    def test_glossary_term_must_be_listed_in_terms(self):
        out = problems_with(lambda p: p.update(plain="Keep a replica.", terms=["quorum"]))
        self.assertTrue(any("'replica', which is not in terms" in x for x in out))

    def test_word_caps(self):
        self.assertTrue(any("plain has 51 words" in x for x in problems_with(lambda p: p.update(plain="a. " * 51))))
        self.assertTrue(any("everyday has 41 words" in x for x in problems_with(lambda p: p.update(everyday="a. " * 41))))

    def test_missing_fields(self):
        for field in ("plain", "everyday", "deep_dive", "terms", "level"):
            with self.subTest(field=field):
                p = good()
                del p[field]
                self.assertTrue(patterns.check_tree(tree_of(p)), field)

    def test_level_must_be_1_2_or_3(self):
        for bad in (0, 4, "2", True, 2.0, None):
            with self.subTest(bad=bad):
                self.assertTrue(any("level must be" in x for x in problems_with(lambda p: p.update(level=bad))))

    def test_quiz_check_level(self):
        def mutate(p):
            p["checks"][1]["level"] = 9
        self.assertTrue(any("check 1 level" in x for x in problems_with(mutate)))
        for bad in (True, 2.0):
            self.assertTrue(any("check 0 level" in x for x in problems_with(lambda p: p["checks"][0].update(level=bad))), bad)
        self.assertTrue(any("check 0 level" in x for x in problems_with(lambda p: p["checks"][0].pop("level"))))


class DeepDiveAndTermsTest(unittest.TestCase):
    def test_point_count_and_shape(self):
        self.assertTrue(any("deep_dive needs" in x for x in problems_with(lambda p: p.update(deep_dive=[{"point": "a", "why": "b"}]))))
        self.assertTrue(any("point 0 needs" in x for x in problems_with(lambda p: p["deep_dive"][0].update(why=""))))

    def test_why_cap(self):
        self.assertTrue(any("why has 61 words" in x for x in problems_with(lambda p: p["deep_dive"][0].update(why="w " * 61))))

    def test_unknown_term(self):
        self.assertTrue(any("'nope' is not in glossary.json" in x for x in problems_with(lambda p: p.update(terms=["replica", "quorum", "nope"]))))


class GlossesTest(unittest.TestCase):
    def test_gloss_must_match_a_line_and_be_short(self):
        def mutate(p):
            p["example"]["glosses"] = {"good": "ok", "not a line": "x", "bad": "w " * 31, "with it": ""}
        out = problems_with(mutate)
        self.assertTrue(any("'not a line' matches no line" in x for x in out))
        self.assertTrue(any("gloss for 'with it' is empty" in x for x in out))
        self.assertTrue(any("gloss for 'bad' has 31 words" in x for x in out))
        self.assertFalse(any("gloss for 'good'" in x for x in out))

    def test_a_matching_gloss_passes(self):
        def mutate(p):
            p["example"]["glosses"] = {"bad": "That is bad."}
        self.assertEqual(problems_with(mutate), [])


class GlossaryFileTest(unittest.TestCase):
    def test_definition_cap_and_shape(self):
        long_def = {"replica": {"definition": "w " * 31, "see": []}, "quorum": {"definition": "ok", "see": "x"}}
        out = problems_with(lambda p: None, glossary=long_def)
        self.assertTrue(any("replica definition has 31 words" in x for x in out))
        self.assertTrue(any("quorum see must be a list" in x for x in out))

    def test_every_term_must_be_used(self):
        glossary = dict(GLOSSARY, extra={"definition": "unused", "see": []})
        p = good()
        p["terms"] = ["replica", "quorum"]
        p["deep_dive"][1]["why"] = "replica quorum"
        out = patterns.check_tree(tree_of(p, extra=vocab_files(glossary)))
        self.assertEqual(out, ["glossary: extra is not used by any pattern"])

    def test_see_must_name_a_real_pattern(self):
        glossary = {"replica": {"definition": "d", "see": ["demo", "ghost"]}, "quorum": GLOSSARY["quorum"]}
        out = problems_with(lambda p: None, glossary=glossary)
        self.assertEqual(out, ["glossary: replica sees 'ghost', which is not a pattern id"])

    def test_a_term_must_occur_in_a_pattern_that_lists_it(self):
        def mutate(p):
            p["deep_dive"][1]["why"] = "only the quorum here"
        out = problems_with(mutate)
        self.assertEqual(out, ["glossary: replica is listed but never occurs in the text of a pattern that lists it"])

    def test_a_term_occurring_only_in_a_pattern_that_does_not_list_it_fails(self):
        p = good()
        p["terms"] = ["quorum"]
        p["deep_dive"][1]["why"] = "replica quorum"
        out = patterns.check_tree(tree_of(p, extra=vocab_files()))
        self.assertTrue(any("replica is not used by any pattern" in x for x in out))

    def test_bad_key_and_unparseable_file(self):
        out = problems_with(lambda p: p.update(terms=["Bad Key"]), glossary={"Bad Key": {"definition": "d", "see": []}})
        self.assertTrue(any("must be lower-case words" in x for x in out))
        tree = tree_of(good(), extra={"glossary.json": "{"})
        self.assertTrue(any("glossary.json: cannot parse" in x for x in patterns.check_tree(tree)))

    def test_the_repo_glossary_and_jargon_are_consistent(self):
        from checks.tree import DiskTree
        from helpers import ROOT
        self.assertEqual(patterns.check_tree(DiskTree(ROOT)), [])


class GlossifierTest(unittest.TestCase):
    def gloss(self, terms=("replica", "sloppy quorum", "quorum")):
        glossary = {t: {"definition": f"def of {t}", "see": []} for t in terms}
        return render_levels.Glossifier(glossary, list(terms))

    def test_wraps_the_first_use_only(self):
        g = self.gloss()
        out = g.render("A replica and another replica.")
        self.assertEqual(out.count("<dfn"), 1)
        self.assertIn("<summary>replica</summary>", out)
        self.assertEqual(g.render("A replica again."), "A replica again.")

    def test_longest_term_wins_and_endings_keep_the_text(self):
        out = self.gloss().render("A sloppy quorum, then Replicas.")
        self.assertIn("<summary>sloppy quorum</summary>", out)
        self.assertIn("<summary>Replicas</summary>", out)

    def test_new_layer_starts_a_fresh_first_use(self):
        g = self.gloss()
        self.assertEqual(g.render("replica").count("<dfn"), 1)
        self.assertEqual(g.render("replica").count("<dfn"), 0)
        g.new_layer()
        self.assertEqual(g.render("replica").count("<dfn"), 1)

    def test_the_longest_matching_term_names_the_popover(self):
        glossary = {"commit": {"definition": "short def", "see": []}, "commitment": {"definition": "long def", "see": []}}
        g = render_levels.Glossifier(glossary, ["commit", "commitment"])
        out = g.render("A commitment, then a committed one.")
        self.assertIn("<summary>commitment</summary><span class=\"gloss-def\">long def", out)
        self.assertIn("<summary>committed</summary><span class=\"gloss-def\">short def", out)

    def test_inflections_are_wrapped_with_their_own_text(self):
        g = render_levels.Glossifier({"acknowledge": {"definition": "d", "see": []}, "latency": {"definition": "d", "see": []}},
                                     ["acknowledge", "latency"])
        out = g.render("Acknowledging the latencies.")
        self.assertIn("<summary>Acknowledging</summary>", out)
        self.assertIn("<summary>latencies</summary>", out)

    def test_text_is_escaped(self):
        out = self.gloss().render("<b>replica</b> & more")
        self.assertIn("&lt;b&gt;", out)
        self.assertNotIn("<b>", out)

    def test_no_terms_is_plain_escaped_text(self):
        self.assertEqual(render_levels.Glossifier({}, []).render("a < b"), "a &lt; b")


class RenderTest(unittest.TestCase):
    def tree(self):
        files = {"tests/fixtures/site/glossary.json": json.dumps(GLOSSARY)}
        tree = site_tree()
        tree.files["glossary.json"] = json.dumps(GLOSSARY).encode()
        p = json.loads(tree.files["patterns/alpha/pattern.json"])
        p.update(level=1, plain="Keep a replica.", everyday="Two notes.", terms=["replica", "quorum"], requires=["beta"],
                 deep_dive=[{"point": "p", "why": "A quorum."}], problem="A replica fails.")
        p["example"]["glosses"] = {"bad: stale": "First line."}
        tree.files["patterns/alpha/pattern.json"] = json.dumps(p).encode()
        return tree

    def page(self, name="p/alpha.html"):
        return build.build_files(self.tree())[name]

    def test_layers_are_open_in_the_static_page(self):
        page = self.page()
        self.assertIn('<details class="layer basics-layer" open>', page)
        self.assertIn('<details class="layer deep-layer" open>', page)
        self.assertLess(page.index("basics-layer"), page.index('id="u-alpha-s1"'))
        self.assertGreater(page.index("deep-layer"), page.index('id="u-alpha-s6"'))

    def test_each_layer_glosses_its_own_first_use(self):
        page = self.page()
        unit = page[page.index('id="u-alpha"'):]
        basics = unit[unit.index("basics-layer"):unit.index('id="u-alpha-s1"')]
        main = unit[unit.index('id="u-alpha-s1"'):unit.index("deep-layer")]
        deep = unit[unit.index("deep-layer"):]
        self.assertEqual(basics.count("<summary>replica</summary>"), 1)
        self.assertIn("<summary>replica</summary>", main)
        self.assertIn("<summary>quorum</summary>", deep)
        self.assertEqual(deep.count("<dfn"), 1)

    def test_card_has_level_mark_and_learn_first(self):
        page = self.page("index.html")
        self.assertIn('class="level-mark" data-level="1"', page)
        self.assertIn("Learn first: ", page)

    def test_glossary_band_and_nav_link(self):
        page = self.page("index.html")
        self.assertIn('id="glossary"', page)
        self.assertIn('<a href="#glossary">', page)
        self.assertIn('<dt id="g-quorum">quorum</dt>', page)

    def test_run_tabs_hold_both_panels_and_a_command(self):
        page = self.page()
        self.assertIn("See the recorded run", page)
        self.assertIn("Run it yourself", page)
        self.assertIn("go run ./patterns/alpha", page)

    def test_site_without_a_glossary_has_no_band_or_link(self):
        page = build.build_files(site_tree())["index.html"]
        self.assertNotIn('id="glossary"', page)
        self.assertNotIn('href="#glossary"', page)

    def test_glosses_follow_the_matching_block(self):
        self.assertIn("What each line means", self.page())


if __name__ == "__main__":
    unittest.main()
