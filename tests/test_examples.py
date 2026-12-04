import json
import os
import shutil
import unittest
from pathlib import Path

from helpers import FakeTree, ROOT
from checks import examples


class FakeRunner:
    """Answers go build with build_result and every binary run from the outputs list."""

    def __init__(self, outputs, build_result=(0, ""), stderr=""):
        self.outputs, self.build_result, self.calls = list(outputs), build_result, []
        self.stderr = stderr

    def run(self, args, cwd):
        self.calls.append(args)
        if args[0] == "go":
            return self.build_result
        return self.outputs.pop(0)

    def run_split(self, args, cwd):
        self.calls.append(args)
        code, out = self.outputs.pop(0)
        return code, out, self.stderr


def tree(expect="a\nb\n"):
    p = {"id": "demo", "example": {"file": "example.go", "run": "go run ./patterns/demo", "expect": expect}}
    return FakeTree({"patterns/demo/pattern.json": json.dumps(p)})


class ExamplesCheckTest(unittest.TestCase):
    def test_matching_output_passes_and_builds_once_runs_five_times(self):
        runner = FakeRunner([(0, "a\nb\n")] * 5)
        self.assertEqual(examples.check_tree(tree(), runner, "."), [])
        self.assertEqual(sum(1 for c in runner.calls if c[0] == "go"), 1)
        self.assertEqual(len(runner.calls), 6)

    def test_difference_names_pattern_and_first_differing_line(self):
        runner = FakeRunner([(0, "a\nX\n")])
        problems = examples.check_tree(tree(), runner, ".")
        self.assertEqual(len(problems), 1)
        self.assertIn("demo", problems[0])
        self.assertIn("line 2: expected 'b', got 'X'", problems[0])

    def test_a_later_run_that_differs_fails(self):
        runner = FakeRunner([(0, "a\nb\n")] * 4 + [(0, "a\nb\nextra\n")])
        problems = examples.check_tree(tree(), runner, ".")
        self.assertIn("run 5", problems[0])

    def test_stderr_output_fails_separately(self):
        runner = FakeRunner([(0, "a\nb\n")] * 5, stderr="warning: x\nmore\n")
        problems = examples.check_tree(tree(), runner, ".")
        self.assertEqual(problems, ["demo: run 1 wrote to stderr: warning: x"])

    def test_build_failure(self):
        problems = examples.check_tree(tree(), FakeRunner([], (2, "boom")), ".")
        self.assertIn("go build exited 2", problems[0])

    def test_run_failure(self):
        problems = examples.check_tree(tree(), FakeRunner([(1, "")]), ".")
        self.assertIn("run 1 exited 1", problems[0])

    def test_pattern_without_example_is_skipped(self):
        files = {"patterns/demo/pattern.json": json.dumps({"id": "demo"})}
        runner = FakeRunner([])
        self.assertEqual(examples.check_tree(FakeTree(files), runner, "."), [])
        self.assertEqual(runner.calls, [])

    def test_first_difference_handles_length(self):
        self.assertIn("<end of output>", examples.first_difference("a\nb", "a"))


@unittest.skipIf(not shutil.which("go") and os.environ.get("REQUIRE_GO") != "1",
                 "INTEGRATION: needs the go toolchain (set REQUIRE_GO=1 to fail instead)")
class ExamplesIntegrationTest(unittest.TestCase):
    """INTEGRATION: builds and runs the real quorum_reads_writes example."""

    def test_real_pattern_matches_its_recorded_output(self):
        self.assertEqual(examples.run(ROOT, {}), [])


if __name__ == "__main__":
    unittest.main()
