import copy
import json
import unittest
from pathlib import Path

from helpers import FakeTree, ROOT
from checks import patterns

EXAMPLE_SRC = 'package main\n\nfunc f(m M) { m.Mark("n", "one"); m.Mark("n", "two"); m.Mark(name, "three") }\n'


EXPECT = "setup line\n\nwithout it\n  bad\n\nwith it\n  good\n\nconclusion\n"


def good_predict():
    return {"question": "What happens?", "options": [
        {"text": "a", "correct": False, "why": "no"}, {"text": "b", "correct": True, "why": "yes"},
        {"text": "c", "correct": False, "why": "no"}], "why_prompt": "Why?", "why_answer": "Because."}


def good():
    quiz = [{"question": f"Q{i}?", "options": [
        {"text": "a", "correct": True, "why": "because"}, {"text": "b", "correct": False, "why": "no"}], "level": 2}
        for i in range(3)]
    return {
        "id": "demo", "title": "Demo", "aliases": [], "canonical": "Demo", "summary": "short", "problem": "p",
        "use_when": "u", "not_for": "n", "cost": "c", "breaks_when": "b",
        "flow": [{"tag": "one", "label": "L1"}, {"tag": "two", "label": "L2"}, {"tag": "three", "label": "L3"}],
        "lanes": [{"name": "client", "kind": "client"}], "confused_with": [{"id": "x", "difference": "d"}],
        "requires": [], "path": "replication_and_sharding", "level": 2, "plain": "Keep two copies. Ask both.",
        "everyday": "Two notes on two doors.", "terms": [],
        "deep_dive": [{"point": "p1", "why": "w1"}, {"point": "p2", "why": "w2"}],
        "origin": {"title": "T", "authors": "A", "year": 1979, "url": "https://doi.org/x"},
        "references": [{"title": "T", "url": "https://x.example/", "kind": "paper"}],
        "chapters": {"1": [5]}, "checks": quiz,
        "pitch": {"prompt": "Explain.", "rubric": ["one", "two"]}, "predict": good_predict(),
        "example": {"file": "example.go", "run": "go run ./patterns/demo", "expect": EXPECT},
        "reviewed": {"by": "me", "date": "2026-12-03"},
    }


def tree_of(p, example=EXAMPLE_SRC, extra=None):
    files = {"patterns/demo/pattern.json": json.dumps(p)}
    if example is not None:
        files["patterns/demo/example.go"] = example
    files.update(extra or {})
    return FakeTree(files)


def problems_of(mutate):
    p = good()
    mutate(p)
    return patterns.check_tree(tree_of(p))


def set_expect(text):
    return lambda p: p["example"].update(expect=text)


def set_predict(**changes):
    def mutate(p):
        p["predict"].update(changes)
    return mutate


class ExpectAndPredictTest(unittest.TestCase):
    def assertOne(self, problems, fragment):
        self.assertEqual(len(problems), 1, problems)
        self.assertIn(fragment, problems[0])

    def test_blocks_are_read(self):
        got, problem = patterns.expect_blocks(EXPECT)
        self.assertIsNone(problem)
        self.assertEqual((got.setup, got.without, got.with_, got.conclusion),
                         (["setup line"], "without it\n  bad", "with it\n  good", ["conclusion"]))

    def test_without_is_not_taken_for_with(self):
        self.assertEqual(patterns.expect_blocks("a\n\nwithout x\n\nwith y\n")[1], None)

    def test_missing_arm(self):
        self.assertOne(problems_of(set_expect("a\n\nwithout it\n  x\n")), "has 1 and 0")
        self.assertOne(problems_of(set_expect("a\n\nwith it\n  x\n")), "has 0 and 1")

    def test_two_arms(self):
        self.assertOne(problems_of(set_expect("without a\n\nwithout b\n\nwith c\n")), "has 2 and 1")
        self.assertOne(problems_of(set_expect("without a\n\nwith b\n\nwith c\n")), "has 1 and 2")

    def test_arms_in_the_wrong_order(self):
        self.assertOne(problems_of(set_expect("with b\n\nwithout a\n")), "must directly follow")

    def test_arms_not_adjacent(self):
        self.assertOne(problems_of(set_expect("without a\n\nmiddle\n\nwith b\n")), "must directly follow")

    def test_good_predict_passes(self):
        self.assertEqual(problems_of(lambda p: None), [])

    def test_predict_missing(self):
        self.assertOne(problems_of(lambda p: p.pop("predict")), "predict is missing")

    def test_wrong_option_count(self):
        self.assertOne(problems_of(lambda p: p["predict"]["options"].pop()), "exactly 3 options")
        self.assertOne(problems_of(lambda p: p["predict"]["options"].append(dict(p["predict"]["options"][0]))), "exactly 3 options")

    def test_two_correct_options(self):
        self.assertOne(problems_of(lambda p: p["predict"]["options"][0].update(correct=True)), "2 correct options")

    def test_no_correct_option(self):
        self.assertOne(problems_of(lambda p: p["predict"]["options"][1].update(correct=False)), "0 correct options")

    def test_option_needs_text_and_why(self):
        self.assertOne(problems_of(lambda p: p["predict"]["options"][0].update(why="")), "option 0 has no why")
        self.assertOne(problems_of(lambda p: p["predict"]["options"][2].update(text=" ")), "option 2 has no text")

    def test_word_caps(self):
        self.assertOne(problems_of(set_predict(question="w " * 16)), "question has 16 words, cap is 15")
        self.assertOne(problems_of(lambda p: p["predict"]["options"][0].update(why="w " * 51)), "why has 51 words")

    def test_why_prompt_and_answer_go_together(self):
        self.assertOne(problems_of(lambda p: p["predict"].pop("why_answer")), "go together")
        self.assertEqual(problems_of(lambda p: [p["predict"].pop("why_answer"), p["predict"].pop("why_prompt")]), [])


class PatternsCheckTest(unittest.TestCase):
    def assertOne(self, problems, fragment):
        self.assertEqual(len(problems), 1, problems)
        self.assertIn(fragment, problems[0])

    def test_good_pattern_passes(self):
        self.assertEqual(patterns.check_tree(tree_of(good())), [])

    def test_no_patterns_passes(self):
        self.assertEqual(patterns.check_tree(FakeTree({"README.md": "x"})), [])

    def test_unreviewed_is_a_problem(self):
        self.assertOne(problems_of(lambda p: p.pop("reviewed")), "demo: not reviewed")

    def test_empty_reviewed_fields_are_not_reviewed(self):
        self.assertOne(problems_of(lambda p: p.update(reviewed={"by": "", "date": "d"})), "not reviewed")

    def test_malformed_json_names_the_file(self):
        problems = patterns.check_tree(FakeTree({"patterns/demo/pattern.json": "{nope"}))
        self.assertOne(problems, "patterns/demo/pattern.json")

    def test_id_must_match_folder(self):
        self.assertOne(problems_of(lambda p: p.update(id="other")), "does not match the folder")

    def test_missing_text_field(self):
        self.assertOne(problems_of(lambda p: p.pop("cost")), "cost is missing")

    def test_word_cap(self):
        self.assertOne(problems_of(lambda p: p.update(summary="w " * 61)), "summary has 61 words")

    def test_word_cap_for_other_fields(self):
        self.assertOne(problems_of(lambda p: p.update(breaks_when="w " * 81)), "breaks_when has 81 words")

    def test_flow_stage_count(self):
        self.assertOne(problems_of(lambda p: p.update(flow=p["flow"][:2])), "3 to 5 stages")

    def test_flow_tag_must_be_emitted_by_the_example(self):
        src = 'package main\n\nfunc f(m M) { m.Mark("n", "one"); m.Mark("n", "three") }\n'
        self.assertOne(patterns.check_tree(tree_of(good(), src)), "'two' is not emitted")

    def test_a_bare_string_is_not_a_mark_call(self):
        src = 'package main\n\nvar _ = []string{"one", "two", "three"}\n'
        self.assertEqual(len(patterns.check_tree(tree_of(good(), src))), 3)

    def test_mark_in_another_non_test_file_counts(self):
        src = 'package main\n'
        other = {"patterns/demo/extra.go": 'package main\n\nfunc g(m M) { m.Mark("n", "one"); m.Mark("n", "two"); m.Mark("n", "three") }\n'}
        self.assertEqual(patterns.check_tree(tree_of(good(), src, other)), [])

    def test_mark_in_a_test_file_does_not_count(self):
        other = {"patterns/demo/example_test.go": EXAMPLE_SRC}
        self.assertEqual(len(patterns.check_tree(tree_of(good(), 'package main\n', other))), 3)

    def test_gofmt_multiline_and_nested_call_marks_count(self):
        src = ('package main\n\nfunc f(m M, w W) {\n\tm.Mark(\n\t\tw.Name(),\n\t\t"one",\n\t)\n'
               '\tm.Mark(w.Name(), "two")\n\tm.Mark("n", "three")\n}\n')
        self.assertEqual(patterns.check_tree(tree_of(good(), src)), [])

    def test_commented_out_marks_do_not_count(self):
        src = ('package main\n\nfunc f(m M) {\n\t// m.Mark("n", "one")\n\t/* m.Mark("n", "two") */\n'
               '\tm.Mark("n", "three")\n}\n')
        self.assertEqual(len(patterns.check_tree(tree_of(good(), src))), 2)

    def test_duplicate_flow_tags(self):
        def dup(p):
            p["flow"][1]["tag"] = "one"
        self.assertOne(problems_of(dup), "'one' is duplicated")

    def test_example_file_must_exist(self):
        self.assertOne(patterns.check_tree(tree_of(good(), None, {"patterns/demo/other.go": EXAMPLE_SRC})), "not in the tree")

    def test_wrong_container_types(self):
        for field, word in (("flow", "list"), ("lanes", "list"), ("references", "list"), ("checks", "list"),
                            ("chapters", "object"), ("origin", "object")):
            for bad in ("text", 5):
                with self.subTest(field=field, bad=bad):
                    problems = problems_of(lambda p: p.update({field: bad}))
                    self.assertIn(f"demo: {field} must be a {word}", problems)

    def test_folder_without_pattern_json(self):
        tree = FakeTree({"patterns/orphan/example.go": "package main\n"})
        self.assertEqual(patterns.check_tree(tree), ["orphan: pattern.json is missing"])

    def test_example_run_must_be_the_pattern_command(self):
        self.assertOne(problems_of(lambda p: p["example"].update(run="go run .")), "example run must be")

    def test_lane_kind(self):
        self.assertOne(problems_of(lambda p: p.update(lanes=[{"name": "a", "kind": "robot"}])), "kind 'robot'")

    def test_origin_year_and_url(self):
        self.assertOne(problems_of(lambda p: p["origin"].update(year="1979")), "origin year")
        self.assertOne(problems_of(lambda p: p["origin"].update(year=3000)), "origin year")
        self.assertOne(problems_of(lambda p: p["origin"].update(url="http://x")), "origin url")
        self.assertOne(problems_of(lambda p: p["origin"].update(authors="")), "origin authors")

    def test_reference_rules(self):
        self.assertOne(problems_of(lambda p: p["references"][0].update(url="ftp://x")), "url must start")
        extra = {"title": "T", "url": "https://x.example/", "kind": "blog"}
        self.assertOne(problems_of(lambda p: p["references"].append(extra)), "kind 'blog'")
        self.assertOne(problems_of(lambda p: p["references"][0].update(title="")), "no title")

    def test_needs_a_free_reference(self):
        book = {"title": "Designing Data-Intensive Applications, 1st ed., ch. 5: X", "url": "https://x.example/", "kind": "book"}
        self.assertOne(problems_of(lambda p: p.update(references=[book])), "freely readable")

    def test_book_reference_must_match_the_citation_form(self):
        free = {"title": "T", "url": "https://x.example/", "kind": "paper"}
        for title in ("B", "Designing Data-Intensive Applications, ch. 5: X", "Designing Data-Intensive Applications, 3rd ed., ch. 5: X"):
            book = {"title": title, "url": "https://x.example/", "kind": "book"}
            self.assertOne(problems_of(lambda p: p.update(references=[free, book])), "citation form")
        ok = {"title": "Designing Data-Intensive Applications, 2nd ed., ch. 14: X", "url": "https://x.example/", "kind": "book"}
        self.assertEqual(problems_of(lambda p: p.update(references=[free, ok])), [])

    def test_book_title_with_a_newline_fails_once(self):
        free = {"title": "T", "url": "https://x.example/", "kind": "paper"}
        for title in ("Designing Data-Intensive Applications, 1st ed., ch. 5: X\n", "Designing Data-Intensive Applications, 1st ed., ch. 5: X\nY"):
            book = {"title": title, "url": "https://x.example/", "kind": "book"}
            self.assertOne(problems_of(lambda p: p.update(references=[free, book])), "citation form")

    def test_book_with_an_empty_title_is_one_problem(self):
        free = {"title": "T", "url": "https://x.example/", "kind": "paper"}
        book = {"title": "", "url": "https://x.example/", "kind": "book"}
        self.assertOne(problems_of(lambda p: p.update(references=[free, book])), "no title")

    def test_chapter_ranges(self):
        self.assertOne(problems_of(lambda p: p.update(chapters={"1": [13]})), "from 1 to 12")
        self.assertOne(problems_of(lambda p: p.update(chapters={"2": [15]})), "from 1 to 14")
        self.assertOne(problems_of(lambda p: p.update(chapters={"3": [1]})), "edition '3'")
        self.assertEqual(problems_of(lambda p: p.update(chapters={"1": [12], "2": [14]})), [])

    def test_quiz_needs_exactly_one_correct(self):
        self.assertOne(problems_of(lambda p: p["checks"][0]["options"][1].update(correct=True)), "2 correct")

    def test_quiz_needs_why(self):
        self.assertOne(problems_of(lambda p: p["checks"][0]["options"][1].update(why="")), "has no why")

    def test_quiz_size(self):
        self.assertOne(problems_of(lambda p: p.update(checks=p["checks"][:2])), "3 to 5 quiz")

    def test_quiz_empty_question(self):
        self.assertOne(problems_of(lambda p: p["checks"][0].update(question=" ")), "empty question")

    def test_pitch_rules(self):
        self.assertOne(problems_of(lambda p: p["pitch"].update(prompt="")), "no prompt")
        self.assertOne(problems_of(lambda p: p["pitch"].update(rubric=["one"])), "at least 2")
        self.assertOne(problems_of(lambda p: p.pop("pitch")), "no pitch")

    def test_example_keys(self):
        self.assertOne(problems_of(lambda p: p["example"].pop("run")), "example run")

    def test_confused_with_shape(self):
        self.assertOne(problems_of(lambda p: p.update(confused_with=[{"id": "x"}])), "confused_with 0")


class RealPatternsTest(unittest.TestCase):
    def test_repo_patterns_fail_only_for_review(self):
        problems = patterns.run(ROOT, {})
        self.assertTrue(all(pr.endswith("not reviewed") for pr in problems), problems)


if __name__ == "__main__":
    unittest.main()
