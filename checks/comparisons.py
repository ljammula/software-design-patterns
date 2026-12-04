"""Each pattern with a compare.go: its comparison runs three times to the same bytes, equal to results.json."""
import json
import tempfile
from pathlib import Path

from checks.runner import Runner, SubprocessRunner
from checks.tree import DiskTree

RUNS = 3
HEADER = ("kind", "without", "with", "distribution", "metrics", "arms")
KINDS = ("safety", "cost")


def folder_ids(tree, name):
    """Ids of the patterns whose folder holds a file called name, sorted."""
    ids = set()
    for path in tree.paths():
        parts = path.split("/")
        if len(parts) == 3 and parts[0] == "patterns" and parts[2] == name:
            ids.add(parts[1])
    return sorted(ids)


def comparison_ids(tree):
    """Ids of the patterns that have a compare.go, sorted."""
    return folder_ids(tree, "compare.go")


def summary(report, arm, group):
    """The named summary of one arm, or {} when the report lacks it."""
    node = report.get("arms")
    for key in (arm, group):
        node = node.get(key) if isinstance(node, dict) else None
    return node if isinstance(node, dict) else {}


def is_count(value):
    return isinstance(value, int) and not isinstance(value, bool) and value >= 0


def param_problems(params):
    """Problems with a sweep's parameter list: each a named object with a list of integer values."""
    if not isinstance(params, list) or not params:
        return ["needs a non-empty params list"]
    for p in params:
        if not (isinstance(p, dict) and isinstance(p.get("name"), str) and p["name"]
                and isinstance(p.get("values"), list) and p["values"] and all(is_count(v) for v in p["values"])):
            return ["has a param without a name or integer values"]
    return []


def row_problems(sweep):
    """Problems with a sweep's rows: counts in range, and one row for every combination of values."""
    expected = 1
    for p in sweep["params"]:
        expected *= len(set(p["values"]))
    seen = set()
    for row in sweep.get("rows") if isinstance(sweep.get("rows"), list) else [None]:
        if not (isinstance(row, dict) and isinstance(row.get("values"), list) and len(row["values"]) == len(sweep["params"])
                and all(is_count(row.get(k)) for k in ("cases", "correct", "completed"))
                and row["correct"] <= row["cases"] and row["completed"] <= row["cases"]):
            return ["has a malformed row"]
        seen.add(tuple(row["values"]))
    values = [set(p["values"]) for p in sweep["params"]]
    if len(seen) != expected or any(v not in values[i] for key in seen for i, v in enumerate(key)):
        return ["lacks a row for every combination of its params"]
    return []


def sweep_problems(sweep):
    """Problems with a results file's sweep; empty when it is well formed."""
    if not isinstance(sweep, dict):
        return ["is not an object"]
    found = param_problems(sweep.get("params"))
    if found:
        return found
    if "total" in sweep and not is_count(sweep["total"]):
        return ["total must be a non-negative integer"]
    return row_problems(sweep)


def rule_problems(pid, report):
    """Problems with what the numbers say, beyond their shape."""
    problems = []
    arms = ("without", "with")
    for arm in arms:
        if summary(report, arm, "all").get("errors", 0) > 0:
            problems.append(f"{pid}: the {arm} arm has errors")
    if report["kind"] == "safety":
        for arm in arms:
            for group in ("fault", "no_fault"):
                if not summary(report, arm, group).get("cases"):
                    problems.append(f"{pid}: a safety comparison needs {group} cases in the {arm} arm")
        total = summary(report, "with", "all")
        if total.get("correct") != total.get("cases"):
            problems.append(f"{pid}: the with arm breaks its own invariant in {total.get('cases', 0) - total.get('correct', 0)} cases")
    elif not (isinstance(report.get("claim"), dict) and report["claim"].get("ok") is True):
        problems.append(f"{pid}: a cost comparison's claim is missing or false")
    if "sweep" in report:
        problems += [f"patterns/{pid}/results.json: sweep {p}" for p in sweep_problems(report["sweep"])]
    return problems + spread_problems(pid, report)


def spread_problems(pid, report):
    """A metric must cover at least one value in every group that has cases without errors."""
    problems = []
    for arm in ("without", "with"):
        for group in ("all", "fault", "no_fault"):
            s = summary(report, arm, group)
            if s.get("cases", 0) - s.get("errors", 0) <= 0:
                continue
            for m in s.get("metrics", []):
                if m.get("n", 0) == 0:
                    problems.append(f"{pid}: metric {m.get('name')} has no values in the {arm} arm, {group} group")
    return problems


def report_problems(pid, text):
    """Problems with one results file's text."""
    try:
        report = json.loads(text)
    except ValueError as e:
        return [f"{pid}: results are not JSON: {e}"]
    if not isinstance(report, dict):
        return [f"{pid}: results are not a JSON object"]
    missing = [k for k in HEADER if k not in report]
    if missing:
        return [f"{pid}: results lack {', '.join(missing)}"]
    if report["kind"] not in KINDS:
        return [f"{pid}: unknown kind {report['kind']!r}"]
    return rule_problems(pid, report)


def run_problems(pid, runner, root, binary):
    """The text of the first run, or the problems that stop the comparison from running steadily."""
    outputs = []
    for n in range(1, RUNS + 1):
        code, out, err = runner.run_split([str(binary), "compare"], root)
        if code != 0:
            return None, [f"{pid}: compare run {n} exited {code}: {(out + err).strip()[:200]}"]
        outputs.append(out)
    if len(set(outputs)) != 1:
        return None, [f"{pid}: compare output differs between runs"]
    return outputs[0], []


def pattern_problems(pid, tree, runner, root, binary):
    code, output = runner.run(["go", "build", "-o", str(binary), f"./patterns/{pid}"], root)
    if code != 0:
        return [f"{pid}: go build exited {code}: {output.strip()[:200]}"]
    text, problems = run_problems(pid, runner, root, binary)
    if problems:
        return problems
    problems = report_problems(pid, text)
    path = f"patterns/{pid}/results.json"
    if path not in tree.paths():
        return problems + [f"{pid}: {path} is missing; run `make compare`"]
    if tree.read_bytes(path).decode("utf-8") != text:
        problems.append(f"{pid}: {path} is stale; run `make compare`")
    return problems


def check_tree(tree, runner: Runner, root):
    ids = comparison_ids(tree)
    problems = [f"{pid}: results.json has no compare.go beside it" for pid in folder_ids(tree, "results.json") if pid not in ids]
    with tempfile.TemporaryDirectory() as tmp:
        for pid in ids:
            problems += pattern_problems(pid, tree, runner, root, Path(tmp) / pid)
    return problems


def run(root, env, tree=None, runner=None):
    return check_tree(tree or DiskTree(root), runner or SubprocessRunner(), root)
