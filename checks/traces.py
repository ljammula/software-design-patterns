"""Each pattern's recorded step traces: well formed, within the caps, pinned to the example's source, and
equal byte for byte to a fresh recording."""
import hashlib
import json
import re
import tempfile
from pathlib import Path

from checks.comparisons import folder_ids
from checks.patterns import load_patterns
from checks.runner import Runner, SubprocessRunner
from checks.tree import DiskTree

SCENARIOS = ("without", "with")
RUNS = 2
SCHEMA = 1
MAX_STEPS = 60
MAX_BYTES = 40 * 1024
MAX_INPUT = 2000
HEADER = ("schema", "source", "pattern", "scenario", "seed", "example_sha256", "stdout", "outcome", "steps", "stages")
STEP_TEXT = ("lane", "name", "to", "input", "note")
ABSOLUTE_PATH = re.compile(r"(?<![\w.:/-])/(?:Users|home|tmp|var|private|root|opt|etc)/|\b[A-Za-z]:\\")
TRACE_FILE = re.compile(r"patterns/([^/]+)/trace-([^/]+)\.json")


def trace_path(pid, scenario):
    return f"patterns/{pid}/trace-{scenario}.json"


def example_sha(tree, pid):
    """sha256 over the pattern folder's non-test .go files, sorted by name: per file its name, NUL, its length, NUL, its content."""
    names = sorted(
        p.rsplit("/", 1)[1] for p in tree.paths()
        if p.startswith(f"patterns/{pid}/") and p.count("/") == 2 and p.endswith(".go") and not p.endswith("_test.go")
    )
    digest = hashlib.sha256()
    for name in names:
        data = tree.read_bytes(f"patterns/{pid}/{name}")
        digest.update(name.encode("utf-8") + b"\0" + str(len(data)).encode("ascii") + b"\0" + data)
    return digest.hexdigest()


def is_int(value):
    return isinstance(value, int) and not isinstance(value, bool)


def reject_float(text):
    raise ValueError(f"float {text} in a trace; traces hold integers only")


def parse(text):
    """The trace object, or a problem string."""
    try:
        doc = json.loads(text, parse_float=reject_float)
    except ValueError as e:
        return None, f"is not JSON: {e}"
    if not isinstance(doc, dict):
        return None, "is not a JSON object"
    missing = [k for k in HEADER if k not in doc]
    return (None, f"lacks {', '.join(missing)}") if missing else (doc, None)


def step_problems(i, step, lanes):
    """Problems with step number i (1-based)."""
    if not isinstance(step, dict):
        return [f"step {i} is not an object"]
    problems = []
    if step.get("n") != i:
        problems.append(f"step {i} has n={step.get('n')!r}")
    if not is_int(step.get("at")) or step["at"] < 0:
        problems.append(f"step {i} has no non-negative integer at")
    for key in STEP_TEXT:
        value = step.get(key, "")
        if not isinstance(value, str):
            problems.append(f"step {i} {key} is not text")
        elif len(value) > MAX_INPUT:
            problems.append(f"step {i} {key} is over {MAX_INPUT} characters")
    if step.get("lane") not in lanes:
        problems.append(f"step {i} lane {step.get('lane')!r} is not a lane of the pattern")
    if not step.get("name"):
        problems.append(f"step {i} has no name")
    return problems


WINDOW_START = "window start"


def first_mark(steps):
    """The name of the first mark step, or None."""
    return next((s.get("name") for s in steps if isinstance(s, dict) and str(s.get("name", "")).startswith("mark ")), None)


def start_problem(i, stage, steps):
    """A stage starts at its `mark <tag>` step. Stage 0 starts at step 1: that step is noted as the window start, or
    the stage's own mark is the first mark and the steps before it (fault starts) are leading setup."""
    step = steps[stage["first"] - 1] if 1 <= stage["first"] <= len(steps) else None
    if not isinstance(step, dict) or step.get("name") == f"mark {stage['tag']}":
        return []
    if i == 0 and stage["first"] == 1 and (step.get("note") == WINDOW_START or first_mark(steps) == f"mark {stage['tag']}"):
        return []
    return [f"stage {stage['tag']!r} does not start at a `mark {stage['tag']}` step"]


def stage_problems(stages, steps, tags):
    """Problems with the stages: known tags, ordered ranges inside the steps, each starting at its mark."""
    problems = []
    previous = 0
    count = len(steps)
    if stages and isinstance(stages[0], dict) and stages[0].get("first") != 1:
        problems.append("the first stage must start at step 1")
    for i, s in enumerate(stages):
        if not (isinstance(s, dict) and isinstance(s.get("tag"), str) and is_int(s.get("first")) and is_int(s.get("last"))):
            return problems + ["a stage lacks tag, first or last"]
        if s["tag"] not in tags:
            problems.append(f"stage tag {s['tag']!r} is not in the pattern's flow")
        if not (previous < s["first"] <= s["last"] <= count):
            problems.append(f"stage {s['tag']!r} range {s['first']}..{s['last']} is out of order or outside the steps")
        problems += start_problem(i, s, steps)
        previous = s["last"]
    return problems


def content_problems(doc, pid, scenario, flow_tags, lanes, window):
    problems = []
    if doc["schema"] != SCHEMA or doc["source"] != "simulated":
        problems.append(f"needs schema {SCHEMA} and source 'simulated'")
    if doc["pattern"] != pid or doc["scenario"] != scenario:
        problems.append(f"names pattern {doc['pattern']!r} scenario {doc['scenario']!r}")
    if not is_int(doc["seed"]) or doc["seed"] < 0:
        problems.append("seed is not a non-negative integer")
    if doc.get("window") != window:
        problems.append(f"window {doc.get('window')!r} is not the pattern's example.trace_window {window!r}")
    for key in ("stdout", "outcome", "example_sha256"):
        if not isinstance(doc[key], str) or not doc[key]:
            problems.append(f"{key} is missing or empty")
    steps, stages = doc["steps"], doc["stages"]
    if not isinstance(steps, list) or not isinstance(stages, list):
        return problems + ["steps and stages must be lists"]
    if not steps or len(steps) > MAX_STEPS:
        problems.append(f"has {len(steps)} steps, needs 1 to {MAX_STEPS}")
    for i, step in enumerate(steps, 1):
        problems += step_problems(i, step, lanes)
    return problems + stage_problems(stages, steps, flow_tags)


def file_problems(text, pid, scenario, flow_tags, lanes, sha, window):
    """Problems with one committed trace file's text, beyond whether it is fresh."""
    doc, problem = parse(text)
    if problem:
        return [problem]
    problems = content_problems(doc, pid, scenario, flow_tags, lanes, window)
    if len(text.encode("utf-8")) > MAX_BYTES:
        problems.append(f"is over {MAX_BYTES} bytes")
    if ABSOLUTE_PATH.search(text):
        problems.append("holds an absolute path")
    if doc["example_sha256"] != sha:
        problems.append("example_sha256 does not match the example's source; run `make trace`")
    return problems


def recorded(runner, root, binary, scenario):
    """The text of a steady recording, or the problem that stops it."""
    outputs = []
    for n in range(1, RUNS + 1):
        code, out, err = runner.run_split([str(binary), "trace", scenario], root)
        if code != 0:
            return None, f"trace run {n} exited {code}: {(out + err).strip()[:200]}"
        outputs.append(out)
    if len(set(outputs)) != 1:
        return None, "trace output differs between runs"
    return outputs[0], None


def scenario_problems(pid, scenario, ctx):
    """Problems with one scenario's file; ctx is (tree, runner, root, binary, flow_tags, lanes, sha, window)."""
    tree, runner, root, binary, flow_tags, lanes, sha, window = ctx
    path = trace_path(pid, scenario)
    if path not in tree.paths():
        return [f"{pid}: {path} is missing; run `make trace`"]
    committed = tree.read_bytes(path).decode("utf-8")
    problems = [f"{path} {p}" for p in file_problems(committed, pid, scenario, flow_tags, lanes, sha, window)]
    fresh, problem = recorded(runner, root, binary, scenario)
    if problem:
        return problems + [f"{pid}: {scenario} {problem}"]
    if fresh != committed:
        problems.append(f"{path} is stale; run `make trace`")
    return problems


def names(items, key):
    return {i[key] for i in items if isinstance(i, dict) and isinstance(i.get(key), str)}


def pattern_problems(pid, data, tree, runner, root, binary):
    code, output = runner.run(["go", "build", "-o", str(binary), f"./patterns/{pid}"], root)
    if code != 0:
        return [f"{pid}: go build exited {code}: {output.strip()[:200]}"]
    ctx = (tree, runner, root, binary, names(data.get("flow") or [], "tag"), names(data.get("lanes") or [], "name"),
           example_sha(tree, pid), (data.get("example") or {}).get("trace_window"))
    problems = []
    for scenario in SCENARIOS:
        problems += scenario_problems(pid, scenario, ctx)
    return problems


def orphan_problems(tree, ids):
    found = [m for m in (TRACE_FILE.fullmatch(p) for p in tree.paths()) if m]
    problems = [f"{pid}: trace files have no trace.go beside them" for pid in sorted({m.group(1) for m in found}) if pid not in ids]
    problems += [f"{m.group(0)} is not a recorded scenario ({', '.join(SCENARIOS)})" for m in found if m.group(2) not in SCENARIOS]
    return problems


def check_tree(tree, runner: Runner, root):
    ids = folder_ids(tree, "trace.go")
    problems = orphan_problems(tree, ids)
    with tempfile.TemporaryDirectory() as tmp:
        for pid, data, parse_problems, _ in load_patterns(tree):
            problems += parse_problems
            if not isinstance(data, dict):
                continue
            if pid not in ids:
                problems.append(f"{pid}: patterns/{pid}/trace.go is missing: every pattern records its traces")
                continue
            problems += pattern_problems(pid, data, tree, runner, root, Path(tmp) / pid)
    return problems


def run(root, env, tree=None, runner=None):
    return check_tree(tree or DiskTree(root), runner or SubprocessRunner(), root)
