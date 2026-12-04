"""No Python function over 25 decision points, counted with stdlib ast."""
import ast
from pathlib import PurePosixPath

from checks.tree import DiskTree

LIMIT = 25
SKIPPED_NAMES = {"__pycache__", "node_modules"}
FUNCTIONS = (ast.FunctionDef, ast.AsyncFunctionDef)


def _is_wildcard_case(case):
    return isinstance(case.pattern, ast.MatchAs) and case.pattern.pattern is None and case.pattern.name is None \
        and case.guard is None


def _points(node):
    if isinstance(node, (ast.If, ast.For, ast.AsyncFor, ast.While, ast.IfExp, ast.ExceptHandler, ast.Assert)):
        return 1
    if isinstance(node, ast.comprehension):
        return 1 + len(node.ifs)
    if isinstance(node, ast.BoolOp):
        return len(node.values) - 1
    if isinstance(node, ast.match_case):
        return 0 if _is_wildcard_case(node) else 1
    return 0


def decision_points(func):
    """1 + decision points in the function body, nested functions counted on their own."""
    total, stack = 1, list(ast.iter_child_nodes(func))
    while stack:
        node = stack.pop()
        if isinstance(node, FUNCTIONS):
            continue
        total += _points(node)
        stack.extend(ast.iter_child_nodes(node))
    return total


def python_paths(tree):
    """.py paths outside dot-directories, caches and node_modules."""
    for path in tree.paths():
        parts = PurePosixPath(path).parts
        if path.endswith(".py") and not any(p.startswith(".") or p in SKIPPED_NAMES for p in parts[:-1]):
            yield path


def check_file(path, source):
    """Problems in one file; `source` is the file's bytes, so the encoding declaration is honoured."""
    try:
        module = ast.parse(source, filename=path)
    except SyntaxError as e:
        return [f"{path}:{e.lineno}: cannot parse: {e.msg}"]
    except (ValueError, UnicodeDecodeError) as e:
        return [f"{path}: cannot parse: {e}"]
    return [
        f"{path}:{n.lineno}: {n.name} has {decision_points(n)} decision points (limit {LIMIT})"
        for n in ast.walk(module)
        if isinstance(n, FUNCTIONS) and decision_points(n) > LIMIT
    ]


def run(root, env, tree=None):
    tree = tree or DiskTree(root)
    return [p for path in python_paths(tree) for p in check_file(path, tree.read_bytes(path))]
