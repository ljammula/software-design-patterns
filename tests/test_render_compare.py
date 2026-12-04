import json
import unittest

from helpers import ROOT, site_tree
import build
import render_compare as rc
from checks import comparisons, patterns
from test_patterns import good, tree_of

FIXTURES = ROOT / "tests" / "fixtures" / "compare"


def fixture(name):
    return json.loads((FIXTURES / f"{name}.json").read_text(encoding="utf-8"))


def tree_with_results(**results):
    return site_tree({f"patterns/{pid}/results.json": json.dumps(r) for pid, r in results.items()})


class SafetyTableTest(unittest.TestCase):
    def setUp(self):
        self.report = fixture("safety")
        self.page = rc.render_compare(self.report)

    def test_caption_names_both_arms_and_the_group_size(self):
        self.assertIn("Without: copies=1. With: copies=3. Fault cases: 6 drawn.", self.page)
        self.assertIn("No-fault cases: 2 drawn.", self.page)

    def test_correct_counts_and_bars_come_from_the_integers(self):
        self.assertIn("2 of 6", self.page)
        self.assertIn("6 of 6", self.page)
        self.assertIn('style="--pct:33"', self.page)
        self.assertIn('style="--pct:100"', self.page)

    def test_operations_completed_and_metric_spreads(self):
        self.assertIn("12 of 12", self.page)
        self.assertIn("3 / 4 / 5", self.page)
        self.assertIn("virtual ms to read (ms), min / median / max", self.page)

    def test_n_shows_only_when_below_the_case_count(self):
        self.assertIn("2 / 8 / 16 (n=4)", self.page)
        self.assertNotIn("3 / 4 / 5 (n=", self.page)

    def test_columns_carry_the_words_and_classes_of_each_arm(self):
        self.assertIn('class="arm-h without">Without</th>', self.page)
        self.assertIn('class="arm-h with">With</th>', self.page)
        self.assertIn('<td class="without">', self.page)
        self.assertIn('<td class="with">', self.page)

    def test_the_simulator_sentence_sits_under_every_table(self):
        self.assertEqual(self.page.count(rc.SIM_NOTE), self.page.count("</table>"))

    def test_distribution_is_in_a_details_and_the_short_table_has_the_meaning(self):
        self.assertIn("<summary>How the faults were drawn</summary><p>Each fault case drops one message in four.</p>", self.page)
        self.assertIn("In the 6 fault cases the rule held 2 times without the pattern and 6 times with it.", self.page)

    def test_a_group_with_no_cases_has_no_table(self):
        self.report["arms"]["without"]["no_fault"]["cases"] = 0
        self.assertNotIn("No-fault cases", rc.render_compare(self.report))

    def test_text_from_the_results_is_escaped(self):
        self.report["without"] = "<script>alert(1)</script>"
        page = rc.render_compare(self.report)
        self.assertNotIn("<script>", page)
        self.assertIn("&lt;script&gt;alert(1)&lt;/script&gt;", page)

    def test_no_arm_without_values_does_not_crash(self):
        self.report["arms"]["with"]["fault"]["metrics"][0] = {"name": "messages", "n": 0}
        self.assertIn("no values", rc.render_compare(self.report))


class CostTableTest(unittest.TestCase):
    def setUp(self):
        self.report = fixture("cost")
        self.page = rc.render_compare(self.report)

    def test_claim_statement_and_verdict(self):
        self.assertIn("<strong>Held.</strong> p99 with the copy is at most half", self.page)
        self.report["claim"]["ok"] = False
        self.assertIn("<strong>Did not hold.</strong>", rc.render_compare(self.report))

    def test_one_table_per_swept_parameter_with_a_row_per_value_and_measure(self):
        self.assertIn("k: median of each measure, without and with the pattern, at every value.", self.page)
        self.assertIn('<th scope="col">k</th><th scope="col">Measure</th>', self.page)
        self.assertIn('<th scope="col">Result</th>', self.page)
        self.assertIn('<th scope="row" rowspan="2">1</th><td>p99 (ms)</td><td class="without">100</td><td class="with">110</td>', self.page)
        self.assertIn('<td>backend calls (calls)</td><td class="without">5</td><td class="with">6</td>', self.page)

    def test_a_worse_claimed_measure_is_marked_and_a_worse_other_one_is_plain(self):
        self.assertEqual(self.page.count('class="loses"'), 1)
        self.assertIn('<td><strong class="loses">worse</strong> (claimed)</td>', self.page)
        self.assertIn("<td>worse</td>", self.page)

    def test_a_better_claimed_measure_says_better_claimed(self):
        self.assertIn("<td>better (claimed)</td>", self.page)

    def test_a_cost_comparison_has_no_fault_split(self):
        self.assertNotIn("No-fault cases", self.page)
        self.assertIn("All cases: 6 drawn.", self.page)
        self.assertNotIn("The stated bound held:", self.page)

    def test_no_correct_row_in_either_table_and_the_claim_line_stands_in(self):
        short = self.page.split('class="cmp-short"')[1].split("</div>")[0]
        self.assertIn("<strong>Held.</strong>", short)
        self.assertNotIn("<table", short)
        self.assertNotIn("Correct", self.page)
        self.assertIn("Operations completed", self.page)


class ShortTableAndBarTest(unittest.TestCase):
    def test_short_table_is_empty_for_a_group_with_no_cases(self):
        report = fixture("safety")
        report["arms"]["without"]["fault"]["cases"] = 0
        self.assertEqual(rc.short_table(report), "")
        self.assertIn('class="cmp-short"', rc.short_table(fixture("safety")))

    def test_a_partial_part_never_reads_empty_or_full(self):
        self.assertEqual(rc.percent(1, 150), 1)
        self.assertEqual(rc.percent(149, 150), 99)
        self.assertEqual((rc.percent(0, 150), rc.percent(150, 150), rc.percent(1, 2), rc.percent(1, 0)), (0, 100, 50, 0))
        self.assertIn("--pct:1", rc.bar(1, 150))


class SweepShapeTest(unittest.TestCase):
    def bad(self, edit):
        report = fixture("safety")
        edit(report["sweep"])
        return report

    def test_each_malformed_sweep_renders_nothing_and_is_named_by_the_check(self):
        edits = {
            "missing pair": lambda s: s["rows"].pop(),
            "key missing": lambda s: s["rows"][0].pop("completed"),
            "value outside params": lambda s: s["rows"][0].update(values=[9, 1]),
            "duplicate pair": lambda s: s["rows"].__setitem__(3, dict(s["rows"][0])),
            "correct above cases": lambda s: s["rows"][0].update(correct=99),
            "no params": lambda s: s.update(params=[]),
            "negative total": lambda s: s.update(total=-1),
        }
        for name, edit in edits.items():
            with self.subTest(name):
                report = self.bad(edit)
                self.assertFalse(rc.usable(report))
                self.assertEqual(rc.render_compare(report), "")
                found = comparisons.report_problems("demo", json.dumps(report))
                self.assertTrue(any(x.startswith("patterns/demo/results.json: sweep ") for x in found), found)

    def test_a_good_sweep_is_usable_and_clean(self):
        self.assertTrue(rc.usable(fixture("safety")))
        self.assertEqual(comparisons.sweep_problems(fixture("safety")["sweep"]), [])

    def test_a_bad_sweep_is_left_out_of_the_script_data(self):
        good = tree_with_results(alpha=fixture("safety"))
        self.assertIn('"sweep"', build.build_files(good)["p/alpha.html"])
        broken = fixture("safety")
        broken["sweep"]["rows"].pop()
        page = build.build_files(tree_with_results(alpha=broken))["p/alpha.html"]
        self.assertNotIn('"sweep"', page)
        self.assertNotIn("With and without", page)


class SweepBlockTest(unittest.TestCase):
    def test_grid_shows_three_facts_per_cell(self):
        page = rc.render_compare(fixture("safety"))
        self.assertIn('<td data-key="1,1"><strong>sometimes stale</strong><br> stale reads: 4<br> finished: 6 of 6<br> overlap: no guarantee</td>', page)
        self.assertIn('<td data-key="2,1"><strong>sometimes stale</strong><br> stale reads: 6', page)
        self.assertIn('<td data-key="2,2"><strong>never stale</strong><br> stale reads: 0<br> finished: 3 of 6<br> overlap: guaranteed</td>', page)
        self.assertIn('<td data-key="1,2"><strong>never stale</strong><br> stale reads: 0<br> finished: 6 of 6<br> overlap: no guarantee</td>', page)
        self.assertIn("W down, R across", page)
        self.assertIn('<div class="sweep-play" hidden></div>', page)

    def test_often_unavailable_when_under_half_finished(self):
        row = {"values": [3, 3], "cases": 30, "correct": 30, "completed": 14}
        self.assertEqual(rc.sweep_facts(row, 3)[-1], "often unavailable")
        self.assertNotIn("often unavailable", rc.sweep_facts({**row, "completed": 15}, 3))
        self.assertEqual(len(rc.sweep_facts({**row, "completed": 15}, 0)), 2)

    def test_a_sweep_of_other_than_two_parameters_is_a_plain_list(self):
        report = fixture("safety")
        report["sweep"] = {"params": [{"name": "W", "values": [1, 2]}],
                           "rows": [{"values": [1], "cases": 6, "correct": 6, "completed": 6},
                                    {"values": [2], "cases": 6, "correct": 3, "completed": 6}]}
        page = rc.render_compare(report)
        self.assertNotIn("data-key", page)
        self.assertIn("<td>2</td><td>3</td><td>6 of 6</td>", page)

    def test_no_sweep_no_block(self):
        report = fixture("cost")
        self.assertNotIn("Try the numbers", rc.render_compare(report))

    def test_the_word_matches_the_script_rule(self):
        self.assertEqual([rc.sweep_cell_word({"cases": 4, "correct": c}) for c in (4, 2, 0)], ["never stale", "sometimes stale", "sometimes stale"])
        self.assertEqual(rc.sweep_cell_word({"cases": 0, "correct": 0}), "never stale")


class WhyPromptTest(unittest.TestCase):
    def test_rendered_as_a_details_after_the_table(self):
        page = rc.render_compare(fixture("safety"), {"prompt": "Why?", "answer": "Because."})
        self.assertIn('<details class="why-prompt compare-why"><summary>Why?</summary><p>Because.</p></details>', page)
        self.assertNotIn("compare-why", rc.render_compare(fixture("safety")))

    def problems(self, why):
        p = good()
        p["compare_why"] = why
        return [x for x in patterns.check_tree(tree_of(p)) if "compare_why" in x]

    def test_valid_prompt_and_answer_pass(self):
        self.assertEqual(self.problems({"prompt": "Why?", "answer": "Because."}), [])

    def test_missing_answer_and_non_object_fail(self):
        self.assertTrue(any("no answer" in x for x in self.problems({"prompt": "Why?"})))
        self.assertTrue(any("must be an object" in x for x in self.problems("why")))

    def test_word_caps_are_40_and_80(self):
        self.assertEqual(self.problems({"prompt": " ".join(["w"] * 40), "answer": " ".join(["w"] * 80)}), [])
        found = self.problems({"prompt": " ".join(["w"] * 41), "answer": " ".join(["w"] * 81)})
        self.assertTrue(any("prompt has 41 words" in x for x in found))
        self.assertTrue(any("answer has 81 words" in x for x in found))


class HeadlineMetricTest(unittest.TestCase):
    def test_default_is_the_first_metric_whose_medians_differ(self):
        report = fixture("safety")
        for arm in ("without", "with"):
            report["arms"][arm]["fault"]["metrics"][0]["median"] = 11  # messages equal, as in the quorum results
        band = rc.render_measured([{"id": "alpha", "title": "Alpha"}], {"alpha": report})
        self.assertIn('<td>virtual ms to read (ms)</td><td class="without">8</td><td class="with">14</td>', band)

    def test_the_pattern_can_name_its_headline_metric(self):
        report = fixture("safety")
        band = rc.render_measured([{"id": "alpha", "title": "Alpha", "headline_metric": "virtual_ms_to_read"}], {"alpha": report})
        self.assertIn('<td>virtual ms to read (ms)</td><td class="without">8</td><td class="with">14</td>', band)
        named_wrong = rc.render_measured([{"id": "alpha", "title": "Alpha", "headline_metric": "nope"}], {"alpha": report})
        self.assertIn("<td>messages</td>", named_wrong)

    def test_when_nothing_differs_the_first_metric_is_used(self):
        report = fixture("safety")
        for arm in ("without", "with"):
            for m in report["arms"][arm]["fault"]["metrics"]:
                m["median"] = 5
        self.assertIn("<td>messages</td>", rc.render_measured([{"id": "alpha", "title": "Alpha"}], {"alpha": report}))

    def test_headline_metric_must_be_a_name(self):
        p = good()
        p["headline_metric"] = ""
        self.assertTrue(any("headline_metric" in x for x in patterns.check_tree(tree_of(p))))
        p["headline_metric"] = "messages"
        self.assertEqual([x for x in patterns.check_tree(tree_of(p)) if "headline_metric" in x], [])

    def test_the_real_quorum_results_headline_is_read_time(self):
        real = json.loads((ROOT / "patterns" / "quorum_reads_writes" / "results.json").read_text(encoding="utf-8"))
        band = rc.render_measured([{"id": "q", "title": "Q"}], {"q": real})
        self.assertIn('<td>virtual ms to read (ms)</td><td class="without">9</td><td class="with">14</td>', band)


class MeasuredBandTest(unittest.TestCase):
    def test_one_row_per_compared_pattern_linking_to_its_unit(self):
        band = rc.render_measured([{"id": "alpha", "title": "Alpha"}, {"id": "beta", "title": "Beta"}],
                                  {"alpha": fixture("safety"), "beta": fixture("cost")})
        self.assertEqual(band.count("<tr><th scope=\"row\">"), 2)
        self.assertIn('<a href="#u-alpha">Alpha</a>', band)
        self.assertIn('<td class="without">2 of 6</td><td class="with">6 of 6</td>', band)
        self.assertIn("<td>messages</td><td class=\"without\">4</td><td class=\"with\">9</td>", band)
        self.assertIn("claim held", band)
        self.assertIn(rc.SIM_NOTE, band)

    def test_a_pattern_without_results_has_no_row_and_no_band_without_any(self):
        band = rc.render_measured([{"id": "alpha", "title": "Alpha"}, {"id": "beta", "title": "Beta"}], {"alpha": fixture("safety")})
        self.assertNotIn("Beta", band)
        self.assertEqual(rc.render_measured([{"id": "alpha", "title": "Alpha"}], {}), "")

    def test_unusable_results_are_left_out(self):
        self.assertEqual(rc.render_measured([{"id": "alpha", "title": "Alpha"}], {"alpha": {"kind": "other"}}), "")
        self.assertEqual(rc.render_compare({"kind": "safety"}), "")


class SiteIntegrationTest(unittest.TestCase):
    def test_unit_band_and_script_data_carry_the_comparison(self):
        files = build.build_files(tree_with_results(alpha=fixture("safety")))
        page, unit = files["index.html"], files["p/alpha.html"]
        self.assertIn('id="measured"', page)
        self.assertIn('href="#measured"', page)
        self.assertIn('<h4>With and without</h4>', unit)
        self.assertIn('"sweep": {', unit)
        self.assertNotIn('"sweep"', page)

    def test_a_site_without_results_has_no_comparison_markup(self):
        page = build.build_files(site_tree())["index.html"]
        self.assertNotIn('id="measured"', page)
        self.assertNotIn("With and without", page)
        self.assertNotIn('href="#measured"', page)

    def test_the_comparison_is_in_step_4(self):
        page = build.build_files(tree_with_results(alpha=fixture("safety")))["p/alpha.html"]
        step = page.split('id="u-alpha-s4"')[1].split('id="u-alpha-s5"')[0]
        self.assertIn("With and without", step)
        self.assertLess(step.index("With and without"), step.index("Use when"))

    def test_build_is_deterministic_with_results(self):
        tree = tree_with_results(alpha=fixture("safety"), beta=fixture("cost"))
        self.assertEqual(build.build_files(tree), build.build_files(tree))


if __name__ == "__main__":
    unittest.main()


class ParamRowResultTest(unittest.TestCase):
    METRICS = [{"name": "p99", "unit": "ms", "better": "lower"},
               {"name": "hit_rate", "unit": "percent", "better": "higher"},
               {"name": "calls", "unit": "calls", "better": "lower"}]
    REPORT = {"metrics": METRICS}

    def rows(self, without, with_, **extra):
        param = {"name": "k", "claim_metric": "hit_rate", "rows": [dict({"value": 7, "without": without, "with": with_}, **extra)]}
        return rc.param_rows(self.REPORT, param)

    def test_lower_is_better_for_a_lower_better_metric_and_higher_for_a_higher_better_one(self):
        cells = self.rows([10, 50, 3], [8, 60, 3]).split("</tr>")
        self.assertIn("<td>better</td>", cells[0])
        self.assertIn("<td>better (claimed)</td>", cells[1])
        self.assertIn("<td>same</td>", cells[2])

    def test_worse_directions_and_only_the_claimed_one_is_a_loss(self):
        out = self.rows([8, 60, 2], [10, 50, 3])
        self.assertEqual(out.count('class="loses"'), 1)
        self.assertIn('<td><strong class="loses">worse</strong> (claimed)</td>', out)
        self.assertEqual(out.count("<td>worse</td>"), 2)

    def test_value_cell_spans_one_row_per_measure(self):
        out = self.rows([1, 1, 1], [1, 1, 1])
        self.assertEqual(out.count("<tr>"), 3)
        self.assertEqual(out.count('<th scope="row"'), 1)
        self.assertIn('<th scope="row" rowspan="3">7</th>', out)

    def test_no_claim_metric_marks_nothing_as_claimed(self):
        param = {"name": "k", "rows": [{"value": 1, "without": [1, 1, 1], "with": [2, 0, 3]}]}
        out = rc.param_rows(self.REPORT, param)
        self.assertNotIn("claimed", out)
        self.assertNotIn("loses", out)

    def test_absent_row_says_not_measured_in_one_spanning_cell(self):
        out = self.rows([0, 0, 0], [0, 0, 0], absent=True)
        self.assertEqual(out, '<tr><th scope="row">7</th><td colspan="4">not measured: no case finished at this value</td></tr>')
