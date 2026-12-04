"""The exit bar: planted faults make the checks fail; the runner survives bad checks."""
import contextlib
import io
import shutil
import tempfile
import types
import unittest
from pathlib import Path

from helpers import ROOT, write
import readme_table
import verify
from checks import Skip, go as go_check


def quiet(fn, *args):
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        result = fn(*args)
    return result, out.getvalue()


def module(run):
    return types.SimpleNamespace(run=run)


def loader(mods):
    """A check loader serving fake modules; a name missing from mods fails to import."""
    def load(name):
        if name not in mods:
            raise ImportError(f"cannot import {name}")
        return mods[name]
    return load


class RunnerTest(unittest.TestCase):
    def test_skip_prints_skip_not_ok_and_is_not_a_failure(self):
        def skipping(root, env):
            raise Skip("no deny list")

        failed, out = quiet(verify.run_checks, ROOT, {}, loader({"a": module(skipping)}), ("a",))
        self.assertEqual(failed, 0)
        self.assertIn("skip a", out)
        self.assertNotIn("ok   a", out)

    def test_exception_becomes_fail_and_loop_continues(self):
        def boom(root, env):
            raise ValueError("bad thing")

        mods = {"a": module(boom), "b": module(lambda r, e: [])}
        failed, out = quiet(verify.run_checks, ROOT, {}, loader(mods), ("a", "b"))
        self.assertEqual(failed, 1)
        self.assertIn("FAIL a", out)
        self.assertIn("ValueError: bad thing", out)
        self.assertIn("ok   b", out)

    def test_import_error_is_fail_and_the_rest_still_run(self):
        mods = {"b": module(lambda r, e: [])}
        failed, out = quiet(verify.run_checks, ROOT, {}, loader(mods), ("a", "b"))
        self.assertEqual(failed, 1)
        self.assertIn("FAIL a", out)
        self.assertIn("ImportError", out)
        self.assertIn("ok   b", out)

    def test_real_import_error_is_fail(self):
        failed, out = quiet(verify.run_checks, ROOT, {}, None, ("no_such_check_module",))
        self.assertEqual(failed, 1)
        self.assertIn("FAIL no_such_check_module", out)

    def test_problems_fail(self):
        failed, out = quiet(verify.run_checks, ROOT, {}, loader({"a": module(lambda r, e: ["p1"])}), ("a",))
        self.assertEqual(failed, 1)
        self.assertIn("     p1", out)


class PlantedFaultTest(unittest.TestCase):
    """INTEGRATION: real temp trees through the real checks (go check excluded)."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name) / "tree"
        self.deny = write(self.tmp.name, "deny.txt", "plantedword\n")
        self.env = {"DENY": str(self.deny), "REQUIRE_DENY": "1"}
        write(self.root, "go.mod", "module example.com/m\n\ngo 1.26\n")
        self.write_readme("Independent of the authors and O'Reilly.")
        write(self.root, "paths.json", '{"paths": []}')
        write(self.root, "catalogue.json", '{"patterns": []}')

    def write_readme(self, line):
        """A README holding `line` and a current (empty) patterns table, so only `line` can fail a check."""
        base = f"{line}\n{readme_table.START}\n{readme_table.END}\n"
        write(self.root, "README.md", readme_table.with_table(base, readme_table.table_text([], {})))

    def _failed(self):
        names = tuple(n for n in verify.CHECKS if n not in ("go", "site"))
        return quiet(verify.run_checks, self.root, self.env, None, names)[0]

    def test_clean_tree_passes(self):
        self.assertEqual(self._failed(), 0)

    def test_leaked_word_fails(self):
        write(self.root, "plans/a.md", "contains PlantedWord here")
        self.assertEqual(self._failed(), 1)

    def test_numbering_token_fails(self):
        write(self.root, "patterns/x/pattern.json", '{"summary": "' + "Fig" + "ure 3-" + "2\"}")
        failed, _ = quiet(verify.run_checks, self.root, self.env, None, ("format_lint",))
        self.assertEqual(failed, 1)

    def test_missing_disclaimer_fails(self):
        self.write_readme("fine")
        self.assertEqual(self._failed(), 1)

    def test_require_deny_without_list_fails(self):
        self.env = {"DENY": str(Path(self.tmp.name) / "missing.txt"), "REQUIRE_DENY": "1"}
        self.assertEqual(self._failed(), 1)

    def test_missing_deny_list_not_required_is_skip(self):
        self.env = {"DENY": str(Path(self.tmp.name) / "missing.txt")}
        failed, out = quiet(verify.run_checks, self.root, self.env, None, ("leak",))
        self.assertEqual(failed, 0)
        self.assertIn("skip leak", out)


@unittest.skipUnless(shutil.which("go"), "INTEGRATION: needs the go toolchain")
class GoIntegrationTest(unittest.TestCase):
    """INTEGRATION: runs the real go toolchain and the real cmd/simlint against a temp module."""

    def test_go_statement_fails_go_check(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write(root, "go.mod", "module example.com/m\n\ngo 1.26\n")
            write(root, "patterns/x/x.go", "package x\n\nfunc F() {\n\tgo func() {}()\n}\n")
            shutil.copytree(ROOT / "cmd" / "simlint", root / "cmd" / "simlint")
            problems = go_check.run(root, {})
        self.assertEqual(len(problems), 1)
        self.assertIn("simlint", problems[0])
        self.assertIn("go statement", problems[0])


if __name__ == "__main__":
    unittest.main()
