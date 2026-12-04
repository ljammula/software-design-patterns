"""Leak check: the whole tree, file names and contents, against a private deny list kept outside the repo."""
from pathlib import Path, PurePosixPath

from checks import Skip
from checks.tree import DiskTree

SKIPPED_PARTS = {".git", "__pycache__"}
PNG_TEXT_CHUNKS = {b"tEXt", b"zTXt", b"iTXt"}
DEFAULT_DENY = "~/.config/software-design-patterns/leak-words.txt"


def deny_words(deny_path):
    """(line number, lowercased word) for each non-blank, non-comment line of the deny list."""
    lines = [ln.strip() for ln in Path(deny_path).read_text(encoding="utf-8").splitlines()]
    return [(i, w.lower()) for i, w in enumerate(lines, 1) if w and not w.startswith("#")]


def scanned_paths(tree, skip=None):
    """Tree paths except .git, caches, the top-level bin/ and the `skip` path."""
    for path in tree.paths():
        parts = PurePosixPath(path).parts
        if SKIPPED_PARTS.intersection(parts) or parts[0] == "bin" or path == skip:
            continue
        yield path


def check_tree_leaks(tree, words, skip=None):
    """Every file in this repo is public: each path string and each file's contents are scanned."""
    problems = []
    for path in scanned_paths(tree, skip):
        problems += [f"{path}: name matches deny-list line {n}" for n, w in words if w in path.lower()]
        problems += scan_file(path, tree.read_bytes(path), words)
    return problems


def png_text_chunks(data):
    """Names of the text metadata chunks in a PNG, or None when the bytes are not a well-formed PNG."""
    if not data.startswith(b"\x89PNG\r\n\x1a\n"):
        return None
    kinds, pos = [], 8
    while pos + 8 <= len(data):
        length, kind = int.from_bytes(data[pos:pos + 4], "big"), data[pos + 4:pos + 8]
        kinds.append(kind)
        pos += 12 + length
    if pos != len(data) or not kinds or kinds[0] != b"IHDR" or kinds[-1] != b"IEND":
        return None
    return [k.decode("ascii") for k in kinds if k in PNG_TEXT_CHUNKS]


def scan_file(path, data, words):
    if path.lower().endswith(".png"):
        chunks = png_text_chunks(data)
        if chunks is None:
            return [f"{path} is not a well-formed PNG, not scanned"]
        return [f"{path} carries text metadata ({', '.join(chunks)}); strip it"] if chunks else []
    try:
        text = data.decode("utf-8").lower()
    except UnicodeDecodeError:
        return [f"{path} is binary, not scanned"]
    return [f"{path} matches deny-list line {line_no}" for line_no, w in words if w in text]


def deny_words_present(deny):
    return Path(deny).is_file() and bool(deny_words(deny))


def _relative_to_root(root, path):
    try:
        return Path(path).resolve().relative_to(Path(root).resolve()).as_posix()
    except ValueError:
        return None


def run(root, env, tree=None):
    deny = Path(env.get("DENY") or DEFAULT_DENY).expanduser()
    if not deny_words_present(deny):
        if env.get("REQUIRE_DENY") == "1":
            return ["REQUIRE_DENY=1 but the deny list is missing or empty"]
        raise Skip("no deny list, nothing was scanned for private words")
    tree = tree or DiskTree(root)
    return check_tree_leaks(tree, deny_words(deny), skip=_relative_to_root(root, deny))
