import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))


def write(root, rel, text):
    path = Path(root) / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    return path


class FakeTree:
    """In-memory Tree: a dict of relative POSIX path -> str or bytes."""

    def __init__(self, files=None):
        self.files = {p: (v.encode("utf-8") if isinstance(v, str) else v) for p, v in (files or {}).items()}

    def paths(self):
        return sorted(self.files)

    def read_bytes(self, path):
        return self.files[path]


class FakeRunner:
    """Runner that replays canned (code, output) results and records calls."""

    def __init__(self, results):
        self.results, self.calls = list(results), []

    def run(self, args, cwd):
        self.calls.append((args, cwd))
        return self.results.pop(0)


FIXTURES = ROOT / "tests" / "fixtures" / "site"


def site_tree(extra=None):
    """FakeTree of the two fixture patterns (as patterns/<id>/pattern.json) plus the real src/ files."""
    files = {
        p.relative_to(FIXTURES).as_posix(): p.read_text(encoding="utf-8")
        for p in sorted(FIXTURES.rglob("*.json"))
    }
    sources = [f for f in sorted((ROOT / "src").iterdir()) if f.suffix in {".js", ".css", ".html"} and ".test." not in f.name]
    files.update({f"src/{f.name}": f.read_text(encoding="utf-8") for f in sources})
    files.update(extra or {})
    return FakeTree(files)
