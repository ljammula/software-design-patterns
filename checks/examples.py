"""Each pattern's example builds and prints exactly its recorded stdout, five runs in a row."""
import tempfile
from pathlib import Path

from checks.patterns import load_patterns
from checks.runner import Runner, SubprocessRunner
from checks.tree import DiskTree

RUNS = 5


def first_difference(want, got):
    """A short description of the first line where got departs from want."""
    want_lines, got_lines = want.split("\n"), got.split("\n")
    for i in range(max(len(want_lines), len(got_lines))):
        a = want_lines[i] if i < len(want_lines) else "<end of output>"
        b = got_lines[i] if i < len(got_lines) else "<end of output>"
        if a != b:
            return f"line {i + 1}: expected {a!r}, got {b!r}"
    return "outputs are equal"


def example_problems(pid, expect, runner, root, binary):
    code, output = runner.run(["go", "build", "-o", str(binary), f"./patterns/{pid}"], root)
    if code != 0:
        return [f"{pid}: go build exited {code}: {output.strip()[:200]}"]
    for n in range(1, RUNS + 1):
        code, output, errors = runner.run_split([str(binary)], root)
        if code != 0:
            return [f"{pid}: run {n} exited {code}: {(output + errors).strip()[:200]}"]
        if errors:
            return [f"{pid}: run {n} wrote to stderr: {errors.splitlines()[0]}"]
        if output != expect:
            return [f"{pid}: run {n} differs from example.expect, {first_difference(expect, output)}"]
    return []


def check_tree(tree, runner: Runner, root):
    problems = []
    with tempfile.TemporaryDirectory() as tmp:
        for pid, data, _, _ in load_patterns(tree):
            example = data.get("example") if isinstance(data, dict) else None
            if isinstance(example, dict) and isinstance(example.get("expect"), str):
                problems += example_problems(pid, example["expect"], runner, root, Path(tmp) / pid)
    return problems


def run(root, env, tree=None, runner=None):
    return check_tree(tree or DiskTree(root), runner or SubprocessRunner(), root)
