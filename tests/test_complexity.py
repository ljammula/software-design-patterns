import ast
import tempfile
import unittest
from pathlib import Path

from helpers import FakeTree, write
from checks import complexity


def points(src):
    return complexity.decision_points(ast.parse(src).body[0])


def big(name, n):
    body = "".join(f"    if x == {i}:\n        pass\n" for i in range(n))
    return f"def {name}(x):\n{body}"


class ComplexityTest(unittest.TestCase):
    def test_counts(self):
        self.assertEqual(points("def f():\n    pass"), 1)
        self.assertEqual(points("def f(a, b, c):\n    if a and b or c:\n        pass"), 4)
        self.assertEqual(points("def f(x):\n    try:\n        pass\n    except A:\n        pass\n    assert x"), 3)
        self.assertEqual(points("def f(x):\n    return 1 if x else 2"), 2)

    def test_each_comprehension_for_clause_counts(self):
        self.assertEqual(points("def f(x):\n    return [i for i in x if i if i > 1]"), 4)
        self.assertEqual(points("def f(x):\n    return [j for i in x for j in i]"), 3)

    def test_match_wildcard_not_counted(self):
        src = "def f(x):\n    match x:\n        case 1:\n            pass\n        case _:\n            pass"
        self.assertEqual(points(src), 2)
        guarded = "def f(x):\n    match x:\n        case _ if x:\n            pass"
        self.assertEqual(points(guarded), 2)

    def test_nested_function_counted_on_its_own(self):
        self.assertEqual(points("def f(x):\n    def g():\n        if x:\n            pass\n    return g"), 1)

    def test_over_limit_reported_and_skipped_dirs(self):
        tree = FakeTree({
            "a.py": big("big", 25),
            "__pycache__/s.py": big("big", 25),
            ".venv/lib/s.py": big("big", 25),
            ".hidden/s.py": big("big", 25),
            "node_modules/s.py": big("big", 25),
            "ok.py": big("ok", 24),
        })
        problems = complexity.run(Path("/unused"), {}, tree)
        self.assertEqual(len(problems), 1)
        self.assertIn("a.py:1: big has 26", problems[0])

    def test_syntax_error_is_a_problem(self):
        problems = complexity.run(Path("/unused"), {}, FakeTree({"a.py": "def (:\n"}))
        self.assertEqual(len(problems), 1)
        self.assertIn("a.py", problems[0])

    def test_undecodable_and_null_byte_files_are_problems_not_crashes(self):
        tree = FakeTree({"a.py": b"x = \"\xff\"\n", "b.py": b"x = 1\x00\n", "c.py": "def ok(): pass\n"})
        problems = complexity.run(Path("/unused"), {}, tree)
        self.assertEqual(len(problems), 2)
        self.assertTrue(problems[0].startswith("a.py") and problems[1].startswith("b.py"))

    def test_integration_real_dir(self):
        """INTEGRATION: run() on a real temp dir through DiskTree."""
        with tempfile.TemporaryDirectory() as tmp:
            write(tmp, "a.py", big("big", 25))
            self.assertEqual(len(complexity.run(Path(tmp), {})), 1)


if __name__ == "__main__":
    unittest.main()
