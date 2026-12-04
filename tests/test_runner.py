import sys
import unittest

from helpers import ROOT
from checks.runner import SubprocessRunner


class RunSplitTest(unittest.TestCase):
    def test_stdout_and_stderr_are_separate(self):
        code, out, err = SubprocessRunner().run_split(
            [sys.executable, "-c", "import sys; print('o'); print('e', file=sys.stderr)"], ROOT)
        self.assertEqual((code, out, err), (0, "o\n", "e\n"))

    def test_run_still_merges_both(self):
        code, output = SubprocessRunner().run(
            [sys.executable, "-c", "import sys; print('o'); print('e', file=sys.stderr)"], ROOT)
        self.assertEqual(code, 0)
        self.assertEqual(sorted(output.split()), ["e", "o"])

    def test_missing_command(self):
        code, out, err = SubprocessRunner().run_split(["no-such-command-xyz"], ROOT)
        self.assertEqual((code, out), (127, ""))
        self.assertIn("cannot run", err)


if __name__ == "__main__":
    unittest.main()
