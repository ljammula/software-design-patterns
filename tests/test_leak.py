import tempfile
import unittest
from pathlib import Path

from helpers import FakeTree, write
from checks import Skip, leak

WORDS = [(1, "secretword")]


class LeakUnitTest(unittest.TestCase):
    def test_word_found_case_insensitively(self):
        tree = FakeTree({"a/b.md": "has SecretWord inside"})
        self.assertEqual(len(leak.check_tree_leaks(tree, WORDS)), 1)

    def test_clean_tree_passes(self):
        self.assertEqual(leak.check_tree_leaks(FakeTree({"a.md": "nothing"}), WORDS), [])

    def test_file_and_directory_names_are_scanned(self):
        tree = FakeTree({"secretword/a.md": "ok", "b/my-SecretWord.md": "ok"})
        problems = leak.check_tree_leaks(tree, WORDS)
        self.assertEqual(len(problems), 2)
        self.assertNotIn("secretword", " ".join(problems).replace("secretword/a.md", "").replace("my-SecretWord.md", "").lower())

    def test_git_pycache_and_bin_skipped(self):
        tree = FakeTree({".git/x": "secretword", "__pycache__/x": "secretword", "bin/x": "secretword"})
        self.assertEqual(leak.check_tree_leaks(tree, WORDS), [])

    def test_skip_path_excluded(self):
        tree = FakeTree({"deny.txt": "secretword"})
        self.assertEqual(leak.check_tree_leaks(tree, WORDS, skip="deny.txt"), [])

    def test_binary_and_malformed_png_reported(self):
        tree = FakeTree({"x.bin": b"\xff\xfe\x00\x80", "x.png": b"not a png"})
        self.assertEqual(len(leak.check_tree_leaks(tree, WORDS)), 2)


class LeakRunTest(unittest.TestCase):
    """Reads a real deny file and a real temp tree."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name) / "tree"
        self.root.mkdir()
        self.deny = write(self.tmp.name, "deny.txt", "# comment\n\nSecretWord\n")

    def test_run_on_real_dir_finds_word(self):
        write(self.root, "a.md", "secretword")
        self.assertEqual(len(leak.run(self.root, {"DENY": str(self.deny)})), 1)

    def test_deny_list_inside_tree_skipped(self):
        write(self.root, "deny.txt", "secretword\n")
        self.assertEqual(leak.run(self.root, {"DENY": str(self.root / "deny.txt")}), [])

    def test_no_deny_list_skips_unless_required(self):
        missing = str(Path(self.tmp.name) / "none.txt")
        with self.assertRaises(Skip):
            leak.run(self.root, {"DENY": missing})
        self.assertEqual(len(leak.run(self.root, {"DENY": missing, "REQUIRE_DENY": "1"})), 1)


if __name__ == "__main__":
    unittest.main()
