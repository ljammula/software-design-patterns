"""Runs every check in checks/ and prints one line each. Exit 1 if any failed."""
import importlib
import os
import sys
from pathlib import Path

from checks import Skip

CHECKS = ("leak", "format_lint", "disclaimer", "patterns", "catalogue", "notes", "readme", "stamps", "examples", "comparisons", "traces", "site", "complexity", "go")


def default_loader(name):
    return importlib.import_module(f"checks.{name}")


def _run_one(name, loader, root, env):
    """Print the check's line; True when it failed. An import error or exception is a failure, not a crash."""
    try:
        problems = loader(name).run(root, env)
    except Skip as skipped:
        print(f"skip {name}: {skipped}")
        return False
    except Exception as e:  # a broken check must not hide the others
        print(f"FAIL {name}")
        print(f"     {type(e).__name__}: {e}")
        return True
    print(("FAIL " if problems else "ok   ") + name)
    for problem in problems:
        print("     " + problem)
    return bool(problems)


def run_checks(root, env, loader=None, names=CHECKS):
    """Return the number of failed checks, printing a line per check. `loader(name)` returns the module."""
    loader = loader or default_loader
    return sum(_run_one(name, loader, root, env) for name in names)


def main():
    root = Path(__file__).resolve().parent
    sys.path.insert(0, str(root))
    return 1 if run_checks(root, dict(os.environ)) else 0


if __name__ == "__main__":
    sys.exit(main())
