import json
import unittest

from helpers import FakeTree
import readme_table
from checks import readme as readme_check

SAFETY = {"kind": "safety", "without": "a", "with": "b", "distribution": "d",
          "metrics": [{"name": "messages", "unit": "messages", "better": "lower"}],
          "arms": {"without": {"fault": {"cases": 30, "correct": 5, "metrics": [{"name": "messages", "n": 1, "median": 9}]}},
                   "with": {"fault": {"cases": 30, "correct": 30, "metrics": [{"name": "messages", "n": 1, "median": 12}]}}}}
COST = {"kind": "cost", "without": "a", "with": "b", "distribution": "d",
        "metrics": [{"name": "calls", "unit": "calls", "better": "lower"}],
        "arms": {"without": {"all": {"cases": 4, "correct": 4, "metrics": [{"name": "calls", "n": 4, "median": 100}]}},
                 "with": {"all": {"cases": 4, "correct": 4, "metrics": [{"name": "calls", "n": 4, "median": 40}]}}}}
READ_ME = f"intro\n\n{readme_table.START}\nold\n{readme_table.END}\n\ntail\n"


def pattern(pid, title):
    return json.dumps({"id": pid, "title": title})


def tree(readme=READ_ME, results=None):
    files = {"README.md": readme, "patterns/b/pattern.json": pattern("b", "Beta"), "patterns/a/pattern.json": pattern("a", "Alpha")}
    for pid, report in (results or {}).items():
        files[f"patterns/{pid}/results.json"] = json.dumps(report)
    return FakeTree(files)


class TableTest(unittest.TestCase):
    def test_rows_follow_title_order_with_the_headline_of_each_kind(self):
        text = readme_table.current(tree(results={"a": SAFETY, "b": COST}))[1]
        rows = [line for line in text.splitlines() if line.startswith("| ") and "go run" in line]
        self.assertEqual(rows, [
            "| Alpha | `go run ./patterns/a` | correct in 5 of 30 fault cases without, 30 of 30 with |",
            "| Beta | `go run ./patterns/b` | calls, median 100 without, 40 with |",
        ])

    def test_a_pattern_without_results_says_so(self):
        text = readme_table.current(tree())[1]
        self.assertEqual(text.count("no comparison yet"), 2)

    def test_text_outside_the_markers_is_kept(self):
        wanted = readme_table.current(tree())[1]
        self.assertTrue(wanted.startswith("intro\n\n" + readme_table.START))
        self.assertTrue(wanted.endswith(readme_table.END + "\n\ntail\n"))

    def test_missing_markers_are_an_error(self):
        with self.assertRaises(ValueError):
            readme_table.current(tree(readme="no markers"))


class CheckTest(unittest.TestCase):
    def test_stale_table_fails_and_fresh_passes(self):
        stale = tree(results={"a": SAFETY})
        self.assertEqual(readme_check.check_tree(stale), ["README.md patterns table is stale, run make readme"])
        fresh = tree(readme=readme_table.current(stale)[1], results={"a": SAFETY})
        self.assertEqual(readme_check.check_tree(fresh), [])

    def test_a_result_change_makes_the_table_stale(self):
        first = tree(results={"a": SAFETY})
        readme = readme_table.current(first)[1]
        changed = json.loads(json.dumps(SAFETY))
        changed["arms"]["without"]["fault"]["correct"] = 6
        self.assertEqual(len(readme_check.check_tree(tree(readme=readme, results={"a": changed}))), 1)

    def test_missing_markers_and_missing_readme_are_reported(self):
        self.assertEqual(len(readme_check.check_tree(tree(readme="x"))), 1)
        self.assertEqual(readme_check.check_tree(FakeTree({})), ["README.md is missing"])


if __name__ == "__main__":
    unittest.main()
