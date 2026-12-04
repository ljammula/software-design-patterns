"""The files of the repo, behind an interface so checks can be unit-tested with an in-memory fake."""
from pathlib import Path
from typing import Protocol

from checks.runner import Runner, SubprocessRunner

WALK_SKIPPED = {".git", "__pycache__"}
GIT_LIST = ["git", "ls-files", "--cached", "--others", "--exclude-standard", "-z"]


class TreeError(Exception):
    """The file list could not be produced; the check fails rather than scan a guess."""


class Tree(Protocol):
    def paths(self) -> list[str]: ...

    def read_bytes(self, path: str) -> bytes: ...


class DiskTree:
    """Files under root. In a git work tree: tracked and untracked-but-not-ignored files (a git failure
    raises TreeError); else a walk."""

    def __init__(self, root, runner: Runner | None = None):
        self.root = Path(root)
        self.runner = runner or SubprocessRunner()

    def paths(self) -> list[str]:
        if (self.root / ".git").exists():
            return sorted(self._git_paths())
        return sorted(self._walk())

    def read_bytes(self, path: str) -> bytes:
        return (self.root / path).read_bytes()

    def _git_paths(self):
        code, output = self.runner.run(GIT_LIST, self.root)
        if code != 0:
            raise TreeError(f"git ls-files failed in {self.root} (exit {code}): {output.strip()[:200]}")
        names = [n for n in output.split("\0") if n]
        return [n for n in names if (self.root / n).is_file()]

    def _walk(self):
        return [
            f.relative_to(self.root).as_posix()
            for f in self.root.rglob("*")
            if f.is_file() and not WALK_SKIPPED.intersection(f.relative_to(self.root).parts)
        ]
