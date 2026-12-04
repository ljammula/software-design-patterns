import json
import os
import shutil
import unittest

from helpers import FakeTree, ROOT
from checks import comparisons


class FakeRunner:
    """Answers go build with build_result and every binary run from the outputs list."""

    def __init__(self, outputs, build_result=(0, "")):
        self.outputs, self.build_result, self.calls = list(outputs), build_result, []

    def run(self, args, cwd):
        self.calls.append(args)
        return self.build_result

    def run_split(self, args, cwd):
        self.calls.append(args)
        code, out = self.outputs.pop(0)
        return code, out, ""


def group(cases, correct=None, errors=0):
    return {"cases": cases, "correct": cases if correct is None else correct, "errors": errors}


def arm(fault=3, no_fault=2, correct=None, errors=0, n=None):
    total = fault + no_fault
    groups = {"all": group(total, correct, errors), "fault": group(fault), "no_fault": group(no_fault)}
    for g in groups.values():
        g["metrics"] = [{"name": "m", "n": g["cases"] if n is None else n}]
    return groups


def report(kind="safety", no_fault=2, with_arm=None, without_arm=None, **changes):
    r = {"kind": kind, "without": "a", "with": "b", "distribution": "d", "metrics": [],
         "arms": {"without": without_arm or arm(no_fault=no_fault), "with": with_arm or arm(no_fault=no_fault)}}
    if kind == "cost":
        r["claim"] = {"ok": True, "statement": "s"}
    r.update(changes)
    return json.dumps(r, indent=2) + "\n"


def tree(committed, with_results=True):
    files = {"patterns/demo/compare.go": "package main", "patterns/other/example.go": "package main"}
    if with_results:
        files["patterns/demo/results.json"] = committed
    return FakeTree(files)


def check(text, committed=None, outputs=None, **kw):
    runner = FakeRunner(outputs or [(0, text)] * 3, **kw)
    return comparisons.check_tree(tree(text if committed is None else committed), runner, "."), runner


class ComparisonsCheckTest(unittest.TestCase):
    def test_matching_output_passes_builds_once_and_runs_three_times(self):
        problems, runner = check(report())
        self.assertEqual(problems, [])
        self.assertEqual(sum(1 for c in runner.calls if c[0] == "go"), 1)
        self.assertEqual(len(runner.calls), 4)

    def test_only_patterns_with_compare_go_are_run(self):
        self.assertEqual(comparisons.comparison_ids(tree("")), ["demo"])

    def test_stale_results_file_fails(self):
        problems, _ = check(report(), committed=report(without="edited"))
        self.assertEqual(len(problems), 1)
        self.assertIn("stale", problems[0])

    def test_missing_results_file_fails(self):
        runner = FakeRunner([(0, report())] * 3)
        problems = comparisons.check_tree(tree("", with_results=False), runner, ".")
        self.assertIn("missing", problems[0])

    def test_runs_that_differ_fail(self):
        problems, _ = check(report(), outputs=[(0, report()), (0, report()), (0, report(distribution="x"))])
        self.assertIn("differs between runs", problems[0])

    def test_non_zero_exit_fails(self):
        problems, _ = check(report(), outputs=[(0, report()), (1, "")])
        self.assertIn("run 2 exited 1", problems[0])

    def test_build_failure(self):
        problems, _ = check(report(), build_result=(2, "boom"))
        self.assertIn("go build exited 2", problems[0])

    def test_not_json_fails(self):
        problems, _ = check("nope")
        self.assertIn("not JSON", problems[0])

    def test_missing_header_field_fails(self):
        r = json.loads(report())
        del r["distribution"]
        problems, _ = check(json.dumps(r))
        self.assertIn("lack distribution", problems[0])

    def test_safety_without_no_fault_group_fails(self):
        problems, _ = check(report(no_fault=0))
        self.assertIn("no_fault cases", problems[0])

    def test_safety_needs_no_fault_cases_in_both_arms(self):
        problems, _ = check(report(without_arm=arm(no_fault=0)))
        self.assertIn("no_fault cases in the without arm", problems[0])

    def test_safety_needs_fault_cases_in_both_arms(self):
        problems, _ = check(report(with_arm=arm(fault=0)))
        self.assertIn("fault cases in the with arm", problems[0])

    def test_cost_needs_no_no_fault_group(self):
        problems, _ = check(report(kind="cost", no_fault=0))
        self.assertEqual(problems, [])

    def test_metric_with_no_values_fails_where_cases_completed(self):
        problems, _ = check(report(with_arm=arm(n=0)))
        self.assertTrue(any("metric m has no values in the with arm" in p for p in problems))

    def test_metric_without_values_is_fine_when_every_case_errored(self):
        a = arm(fault=0, no_fault=0)
        self.assertEqual(comparisons.spread_problems("demo", {"arms": {"with": a, "without": a}}), [])

    def test_errors_in_any_arm_fail(self):
        problems, _ = check(report(without_arm=arm(errors=1)))
        self.assertIn("without arm has errors", problems[0])

    def test_with_arm_breaking_its_invariant_fails(self):
        problems, _ = check(report(with_arm=arm(correct=4)))
        self.assertIn("breaks its own invariant in 1 cases", problems[0])

    def test_without_arm_may_be_incorrect(self):
        problems, _ = check(report(without_arm=arm(correct=1)))
        self.assertEqual(problems, [])

    def test_cost_claim_must_hold(self):
        r = json.loads(report(kind="cost"))
        r["claim"]["ok"] = False
        problems, _ = check(json.dumps(r))
        self.assertIn("claim is missing or false", problems[0])
        del r["claim"]
        problems, _ = check(json.dumps(r))
        self.assertIn("claim is missing or false", problems[0])

    def test_results_without_compare_go_fail(self):
        files = {"patterns/demo/compare.go": "x", "patterns/demo/results.json": report(),
                 "patterns/lost/results.json": "{}"}
        problems = comparisons.check_tree(FakeTree(files), FakeRunner([(0, report())] * 3), ".")
        self.assertEqual(problems, ["lost: results.json has no compare.go beside it"])


@unittest.skipIf(not shutil.which("go") and os.environ.get("REQUIRE_GO") != "1",
                 "INTEGRATION: needs the go toolchain (set REQUIRE_GO=1 to fail instead)")
class ComparisonsIntegrationTest(unittest.TestCase):
    """INTEGRATION: runs the real quorum_reads_writes comparison."""

    def test_real_results_are_fresh(self):
        self.assertEqual(comparisons.run(ROOT, {}), [])


if __name__ == "__main__":
    unittest.main()
