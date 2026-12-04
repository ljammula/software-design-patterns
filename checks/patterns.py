"""Pattern contract: every patterns/<id>/pattern.json has the fields, caps and shapes the plan requires."""
import json
import re
from collections import namedtuple

from checks.format_lint import BOOK_CITATION
from checks.levels import EMPTY_VOCAB, glossary_problems, level_problems, load_vocab
from checks.tree import DiskTree

PATTERN_FILE = re.compile(r"patterns/([^/]+)/pattern\.json")
TEXT_FIELDS = ("title", "canonical", "summary", "problem", "use_when", "not_for", "cost", "breaks_when", "path")
LIST_FIELDS = ("aliases", "requires", "confused_with")
FILLED_FIELDS = (
    ("flow", list), ("lanes", list), ("references", list), ("chapters", dict), ("checks", list), ("origin", dict),
)
KIND_WORD = {list: "list", dict: "object"}
WORD_CAPS = {"summary": 60, "problem": 80, "use_when": 80, "not_for": 80, "cost": 80, "breaks_when": 80}
LANE_KINDS = {"client", "node", "storage", "network", "person"}
REFERENCE_KINDS = {"paper", "vendor", "post", "book"}
FREE_KINDS = {"paper", "vendor", "post"}
CHAPTER_LIMITS = {"1": 12, "2": 14}
FLOW_STAGES = range(3, 6)
QUIZ_SIZE = range(3, 6)
EXAMPLE_KEYS = ("file", "run", "expect")
PREDICT_OPTIONS = 3
PREDICT_CAPS = {"question": 15, "why_prompt": 30, "why_answer": 60}
PREDICT_OPTION_CAPS = {"text": 25, "why": 50}
COMPARE_WHY_CAPS = {"prompt": 40, "answer": 80}


def filled(value):
    return isinstance(value, str) and bool(value.strip())


def quiz_problems(label, questions):
    problems = []
    for i, q in enumerate(questions):
        where = f"{label} check {i}"
        if not isinstance(q, dict):
            problems.append(f"{where}: not an object")
            continue
        problems += _question_problems(where, q.get("question"), q.get("options"))
    return problems


def _question_problems(where, text, options):
    problems = [] if filled(text) else [f"{where}: empty question"]
    if not isinstance(options, list) or len(options) < 2 or not all(isinstance(o, dict) for o in options):
        return problems + [f"{where}: fewer than 2 options"]
    right = sum(1 for o in options if o.get("correct") is True)
    if right != 1:
        problems.append(f"{where}: {right} correct options, expected 1")
    for j, o in enumerate(options):
        if not filled(o.get("why")):
            problems.append(f"{where}: option {j} has no why")
        if not filled(o.get("text")):
            problems.append(f"{where}: option {j} has no text")
    return problems


def pitch_problems(label, pitch):
    if not isinstance(pitch, dict):
        return [f"{label}: no pitch"]
    problems = [] if filled(pitch.get("prompt")) else [f"{label}: pitch has no prompt"]
    rubric = pitch.get("rubric")
    if not (isinstance(rubric, list) and len(rubric) >= 2 and all(filled(r) for r in rubric)):
        problems.append(f"{label}: pitch rubric needs at least 2 non-empty lines")
    return problems


def field_problems(label, p):
    problems = [f"{label}: {f} is missing or empty" for f in TEXT_FIELDS if not filled(p.get(f))]
    problems += [f"{label}: {f} must be a list" for f in LIST_FIELDS if not isinstance(p.get(f), list)]
    for name, kind in FILLED_FIELDS:
        value = p.get(name)
        if value is not None and not isinstance(value, kind):
            problems.append(f"{label}: {name} must be a {KIND_WORD[kind]}")
        elif not value:
            problems.append(f"{label}: {name} is missing or empty")
    for name, cap in WORD_CAPS.items():
        words = len(p[name].split()) if isinstance(p.get(name), str) else 0
        if words > cap:
            problems.append(f"{label}: {name} has {words} words, cap is {cap}")
    return problems


def flow_problems(label, flow):
    if not isinstance(flow, list):
        return []
    problems = [] if len(flow) in FLOW_STAGES else [f"{label}: flow needs 3 to 5 stages, has {len(flow)}"]
    for i, s in enumerate(flow):
        if not (isinstance(s, dict) and filled(s.get("tag")) and filled(s.get("label"))):
            problems.append(f"{label}: flow stage {i} needs a tag and a label")
    return problems


def lane_problems(label, lanes):
    problems = []
    for i, lane in enumerate(lanes if isinstance(lanes, list) else []):
        if not (isinstance(lane, dict) and filled(lane.get("name"))):
            problems.append(f"{label}: lane {i} needs a name")
        elif lane.get("kind") not in LANE_KINDS:
            problems.append(f"{label}: lane {lane['name']} has kind {lane.get('kind')!r}, expected one of {sorted(LANE_KINDS)}")
    return problems


def origin_problems(label, origin):
    if not isinstance(origin, dict):
        return []
    problems = [f"{label}: origin {f} is empty" for f in ("title", "authors") if not filled(origin.get(f))]
    year = origin.get("year")
    if not (isinstance(year, int) and not isinstance(year, bool) and 1900 <= year <= 2100):
        problems.append(f"{label}: origin year must be an integer from 1900 to 2100")
    if not str(origin.get("url", "")).startswith("https://"):
        problems.append(f"{label}: origin url must start with https://")
    return problems


def reference_problems(label, refs):
    problems = []
    refs = refs if isinstance(refs, list) else []
    for i, r in enumerate(refs):
        if not isinstance(r, dict):
            problems.append(f"{label}: reference {i} is not an object")
            continue
        if not filled(r.get("title")):
            problems.append(f"{label}: reference {i} has no title")
        if not str(r.get("url", "")).startswith("https://"):
            problems.append(f"{label}: reference {i} url must start with https://")
        if r.get("kind") == "book" and filled(r.get("title")) and not BOOK_CITATION.fullmatch(str(r["title"])):
            problems.append(f"{label}: reference {i} book title is not in the fixed citation form")
        if r.get("kind") not in REFERENCE_KINDS:
            problems.append(f"{label}: reference {i} kind {r.get('kind')!r} is not one of {sorted(REFERENCE_KINDS)}")
    if refs and not any(isinstance(r, dict) and r.get("kind") in FREE_KINDS for r in refs):
        problems.append(f"{label}: needs a freely readable reference of kind paper, vendor or post")
    return problems


def chapter_problems(label, chapters):
    if not isinstance(chapters, dict):
        return []
    problems = []
    for edition, numbers in chapters.items():
        top = CHAPTER_LIMITS.get(edition)
        if top is None:
            problems.append(f"{label}: chapters edition {edition!r} must be \"1\" or \"2\"")
        elif not (isinstance(numbers, list) and numbers and all(
                isinstance(n, int) and not isinstance(n, bool) and 1 <= n <= top for n in numbers)):
            problems.append(f"{label}: chapters edition {edition} needs chapter numbers from 1 to {top}")
    return problems


Expect = namedtuple("Expect", "setup without with_ conclusion")


def expect_blocks(expect):
    """Split `example.expect` into blank-line separated blocks and read the arms.

    Returns (Expect of block lists, problem or None). Exactly one block starts `without ` and exactly one starts
    `with `; the `without` block comes first and the two are neighbours. Blocks before them are setup, blocks
    after are conclusion."""
    blocks = [b for b in re.split(r"\n\s*\n", expect.strip("\n")) if b.strip()]
    first = [i for i, b in enumerate(blocks) if b.startswith("without ")]
    second = [i for i, b in enumerate(blocks) if b.startswith("with ")]
    if len(first) != 1 or len(second) != 1:
        return None, (f"example.expect needs exactly one block starting 'without ' and one starting 'with ', "
                      f"has {len(first)} and {len(second)}")
    if second[0] != first[0] + 1:
        return None, "example.expect: the 'with ' block must directly follow the 'without ' block"
    return Expect(blocks[:first[0]], blocks[first[0]], blocks[second[0]], blocks[second[0] + 1:]), None


def example_problems(label, example):
    if not isinstance(example, dict):
        return [f"{label}: example is missing"]
    problems = [f"{label}: example {k} is missing or empty" for k in EXAMPLE_KEYS if not filled(example.get(k))]
    if filled(example.get("expect")):
        problems += [f"{label}: {p}" for p in [expect_blocks(example["expect"])[1]] if p]
    command = f"go run ./patterns/{label}"
    if filled(example.get("run")) and example["run"] != command:
        problems.append(f"{label}: example run must be {command!r}")
    return problems


def over_cap(label, name, value, cap):
    words = len(value.split()) if isinstance(value, str) else 0
    return [f"{label}: {name} has {words} words, cap is {cap}"] if words > cap else []


def predict_option_problems(label, options):
    if not isinstance(options, list) or len(options) != PREDICT_OPTIONS or not all(isinstance(o, dict) for o in options):
        return [f"{label}: predict needs exactly {PREDICT_OPTIONS} options"]
    problems = []
    right = sum(1 for o in options if o.get("correct") is True)
    if right != 1:
        problems.append(f"{label}: predict has {right} correct options, expected 1")
    for j, o in enumerate(options):
        for field, cap in PREDICT_OPTION_CAPS.items():
            if not filled(o.get(field)):
                problems.append(f"{label}: predict option {j} has no {field}")
            problems += over_cap(f"{label}: predict option {j}", field, o.get(field), cap)
        if not isinstance(o.get("correct"), bool):
            problems.append(f"{label}: predict option {j} correct must be true or false")
    return problems


def predict_problems(label, predict):
    if not isinstance(predict, dict):
        return [f"{label}: predict is missing"]
    problems = [] if filled(predict.get("question")) else [f"{label}: predict has no question"]
    for name, cap in PREDICT_CAPS.items():
        problems += over_cap(f"{label}: predict", name, predict.get(name), cap)
    problems += predict_option_problems(label, predict.get("options"))
    asked, answered = predict.get("why_prompt"), predict.get("why_answer")
    if (asked is None) != (answered is None) or any(v is not None and not filled(v) for v in (asked, answered)):
        problems.append(f"{label}: predict why_prompt and why_answer go together and must not be empty")
    return problems


def compare_why_problems(label, why):
    """The optional question under the comparison table: {prompt, answer}, each filled and within its cap."""
    if why is None:
        return []
    if not isinstance(why, dict):
        return [f"{label}: compare_why must be an object"]
    problems = []
    for name, cap in COMPARE_WHY_CAPS.items():
        if not filled(why.get(name)):
            problems.append(f"{label}: compare_why has no {name}")
        problems += over_cap(f"{label}: compare_why", name, why.get(name), cap)
    return problems


def confused_problems(label, items):
    problems = []
    for i, c in enumerate(items if isinstance(items, list) else []):
        if not (isinstance(c, dict) and filled(c.get("id")) and filled(c.get("difference"))):
            problems.append(f"{label}: confused_with {i} needs an id and a difference")
    return problems


def review_problems(label, p):
    reviewed = p.get("reviewed")
    if isinstance(reviewed, dict) and filled(reviewed.get("by")) and filled(reviewed.get("date")):
        return []
    return [f"{label}: not reviewed"]


GO_COMMENT = re.compile(r"/\*.*?\*/|//[^\n]*", re.S)
# Mark(<first argument, may hold one level of nested calls>, "<tag>"[,]) across lines, as gofmt writes it
MARK_CALL = r'\bMark\(\s*(?:[^(),]|\([^()]*\))+,\s*"{tag}"\s*,?\s*\)'


def strip_go_comments(text):
    return GO_COMMENT.sub("", text)


def tag_problems(label, p, folder):
    """Each flow tag is unique and appears in a Mark(<node>, "<tag>") call of a non-test .go file."""
    flow = p.get("flow")
    if not isinstance(flow, list):
        return []
    problems = []
    if example_name(p) not in folder.names:
        problems.append(f"{label}: the example file named in example.file is not in the tree")
    tags = [s["tag"] for s in flow if isinstance(s, dict) and filled(s.get("tag"))]
    problems += [f"{label}: flow tag {t!r} is duplicated" for t in dict.fromkeys(tags) if tags.count(t) > 1]
    for t in dict.fromkeys(tags):
        if not re.search(MARK_CALL.format(tag=re.escape(t)), strip_go_comments(folder.go_text)):
            problems.append(f"{label}: flow tag {t!r} is not emitted by a Mark call in the pattern")
    return problems


def example_name(p):
    example = p.get("example")
    return example.get("file") if isinstance(example, dict) else None


FIELD_CHECKS = (
    (flow_problems, "flow"), (lane_problems, "lanes"), (origin_problems, "origin"),
    (reference_problems, "references"), (chapter_problems, "chapters"), (example_problems, "example"),
    (confused_problems, "confused_with"), (predict_problems, "predict"), (compare_why_problems, "compare_why"),
)


def pattern_problems(pid, p, folder, vocab=EMPTY_VOCAB):
    if not isinstance(p, dict):
        return [f"{pid}: pattern.json is not an object"]
    problems = field_problems(pid, p)
    if p.get("id") != pid:
        problems.append(f"{pid}: id {p.get('id')!r} does not match the folder name")
    for check, field in FIELD_CHECKS:
        problems += check(pid, p.get(field))
    questions = p.get("checks")
    if isinstance(questions, list):
        problems += quiz_problems(pid, questions)
        if len(questions) not in QUIZ_SIZE:
            problems.append(f"{pid}: needs 3 to 5 quiz questions, has {len(questions)}")
    if "headline_metric" in p and not filled(p["headline_metric"]):
        problems.append(f"{pid}: headline_metric must be a metric name")
    problems += pitch_problems(pid, p.get("pitch")) + level_problems(pid, p, vocab)
    return problems + tag_problems(pid, p, folder) + review_problems(pid, p)


Folder = namedtuple("Folder", "names go_text")


def folder_of(tree_paths, pid):
    """The file names under patterns/<id>/, relative to it."""
    prefix = f"patterns/{pid}/"
    return [p[len(prefix):] for p in tree_paths if p.startswith(prefix)]


def load_patterns(tree):
    """[(id, parsed or None, parse problems, Folder)] for every pattern.json in the tree."""
    paths = tree.paths()
    found = []
    for path in sorted(paths):
        m = PATTERN_FILE.fullmatch(path)
        if not m:
            continue
        pid = m.group(1)
        names = folder_of(paths, pid)
        go_files = [n for n in names if n.endswith(".go") and not n.endswith("_test.go") and "/" not in n]
        text = "\n".join(tree.read_bytes(f"patterns/{pid}/{n}").decode("utf-8", "replace") for n in go_files)
        folder = Folder(frozenset(names), text)
        try:
            data = json.loads(tree.read_bytes(path).decode("utf-8"))
        except (ValueError, UnicodeDecodeError) as e:
            found.append((pid, None, [f"{path}: cannot parse: {e}"], folder))
            continue
        found.append((pid, data, [], folder))
    return found


def folders_without_pattern_json(tree):
    paths = tree.paths()
    ids = {p.split("/")[1] for p in paths if p.startswith("patterns/") and p.count("/") >= 2}
    return [f"{pid}: pattern.json is missing" for pid in sorted(ids) if f"patterns/{pid}/pattern.json" not in paths]


def check_tree(tree):
    vocab, problems = load_vocab(tree)
    problems = problems + folders_without_pattern_json(tree)
    found = load_patterns(tree)
    for pid, data, parse_problems, folder in found:
        problems += parse_problems or pattern_problems(pid, data, folder, vocab)
    parsed = [data for _, data, _, _ in found if isinstance(data, dict)]
    return problems + glossary_problems(vocab.glossary, parsed)


def run(root, env, tree=None):
    return check_tree(tree or DiskTree(root))
