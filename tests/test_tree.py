import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from helpers import FakeRunner, write
from checks.tree import DiskTree, TreeError


class DiskTreeUnitTest(unittest.TestCase):
    """Uses a fake runner for the git call and a real temp dir for the files."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)

    def test_walk_when_no_git_dir(self):
        write(self.root, "a/b.txt", "x")
        write(self.root, "__pycache__/c.pyc", "x")
        runner = FakeRunner([])
        self.assertEqual(DiskTree(self.root, runner).paths(), ["a/b.txt"])
        self.assertEqual(runner.calls, [])

    def test_git_listing_used_and_deleted_files_dropped(self):
        write(self.root, ".git/HEAD", "x")
        write(self.root, "keep.md", "x")
        runner = FakeRunner([(0, "keep.md\0gone.md\0")])
        self.assertEqual(DiskTree(self.root, runner).paths(), ["keep.md"])
        self.assertEqual(runner.calls[0][0][:2], ["git", "ls-files"])

    def test_git_failure_fails_closed(self):
        write(self.root, ".git/HEAD", "x")
        write(self.root, "a.md", "x")
        with self.assertRaises(TreeError):
            DiskTree(self.root, FakeRunner([(128, "fatal")])).paths()

    def test_read_bytes(self):
        write(self.root, "a.md", "hi")
        self.assertEqual(DiskTree(self.root, FakeRunner([])).read_bytes("a.md"), b"hi")


@unittest.skipUnless(shutil.which("git"), "INTEGRATION: needs git")
class DiskTreeGitIntegrationTest(unittest.TestCase):
    """INTEGRATION: real git in a temp repo."""

    def test_ignored_files_not_listed(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            subprocess.run(["git", "init", "-q"], cwd=root, check=True)
            write(root, ".gitignore", ".DS_Store\nbin/\n")
            write(root, ".DS_Store", "x")
            write(root, "bin/tool", "x")
            write(root, "a.md", "x")
            self.assertEqual(DiskTree(root).paths(), [".gitignore", "a.md"])


if __name__ == "__main__":
    unittest.main()
