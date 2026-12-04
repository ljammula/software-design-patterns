import subprocess
import unittest
from unittest import mock

from helpers import FakeRunner
from checks import go
from checks import runner


class GoCheckTest(unittest.TestCase):
    def test_all_pass(self):
        runner = FakeRunner([(0, "")] * 4)
        self.assertEqual(go.run("/r", {}, runner), [])
        self.assertEqual([c[0] for c in runner.calls], [go.GOFMT] + [list(a) for a in go.COMMANDS])
        self.assertTrue(all(c[1] == "/r" for c in runner.calls))

    def test_failure_is_a_problem_with_first_40_lines(self):
        output = "\n".join(f"line{i}" for i in range(100))
        problems = go.run("/r", {}, FakeRunner([(0, ""), (0, ""), (1, output), (0, "")]))
        self.assertEqual(len(problems), 1)
        self.assertIn("go test ./...", problems[0])
        self.assertIn("line39", problems[0])
        self.assertNotIn("line40", problems[0])

    def test_every_command_runs_even_after_failure(self):
        self.assertEqual(len(go.run("/r", {}, FakeRunner([(0, ""), (1, "a"), (1, "b"), (1, "c")]))), 3)


class GofmtTest(unittest.TestCase):
    def test_a_listed_file_is_a_problem_even_at_exit_0(self):
        problems = go.run("/r", {}, FakeRunner([(0, "patterns/x/example.go\n")] + [(0, "")] * 3))
        self.assertEqual(len(problems), 1)
        self.assertIn("patterns/x/example.go", problems[0])

    def test_clean_gofmt_output_passes(self):
        self.assertEqual(go.gofmt_problems(FakeRunner([(0, "")]), "/r"), [])

    def test_gofmt_failure_is_a_problem(self):
        self.assertEqual(len(go.gofmt_problems(FakeRunner([(2, "")]), "/r")), 1)


class GoUsesSharedRunner(unittest.TestCase):
    def test_go_and_tree_share_runner_module(self):
        self.assertIs(go.SubprocessRunner, runner.SubprocessRunner)


class SubprocessRunnerTest(unittest.TestCase):
    def test_missing_binary_is_127(self):
        with mock.patch("subprocess.run", side_effect=FileNotFoundError("no go")):
            code, out = runner.SubprocessRunner().run(["go"], ".")
        self.assertEqual(code, 127)
        self.assertIn("no go", out)

    def test_timeout_is_a_problem(self):
        with mock.patch("subprocess.run", side_effect=subprocess.TimeoutExpired(["go"], 600)):
            code, out = runner.SubprocessRunner().run(["go"], ".")
        self.assertNotEqual(code, 0)
        self.assertIn("timed out", out)

    def test_timeout_argument_passed(self):
        done = subprocess.CompletedProcess(["go"], 0, "o", "e")
        with mock.patch("subprocess.run", return_value=done) as run:
            self.assertEqual(runner.SubprocessRunner().run(["go"], "."), (0, "oe"))
        self.assertEqual(run.call_args.kwargs["timeout"], 600)


if __name__ == "__main__":
    unittest.main()
