import hashlib
import json
import unittest

from helpers import FakeTree
from checks import traces

SOURCE = "package main\n"
FIXTURE_SHA = "1632e5a89fb8c156ab9d2328d864255de42859ed8d4fa3081746d5d1015fe866"  # also pinned in sim/trace/trace_test.go


def sha_of(files):
    """The folder hash written out longhand: per file its name, NUL, its length, NUL, its content."""
    digest = hashlib.sha256()
    for name, text in files:
        digest.update(name.encode() + b"\0" + str(len(text)).encode() + b"\0" + text.encode())
    return digest.hexdigest()


SHA = sha_of([("example.go", SOURCE), ("trace.go", "package main")])
PATTERN = {"flow": [{"tag": "go", "label": "x"}], "lanes": [{"name": "a", "kind": "client"}, {"name": "b", "kind": "node"}]}


def trace(scenario="with", **changes):
    doc = {
        "schema": 1, "source": "simulated", "pattern": "demo", "scenario": scenario, "seed": 7, "example_sha256": SHA,
        "stdout": "out\n", "outcome": "ok",
        "steps": [{"n": 1, "at": 0, "lane": "a", "name": "mark go"}, {"n": 2, "at": 3, "lane": "a", "name": "send m", "to": "b", "input": "{1}"}],
        "stages": [{"tag": "go", "first": 1, "last": 2}],
    }
    doc.update(changes)
    return json.dumps(doc, indent=2) + "\n"


def tree(without=None, with_=None, extra=None, source=SOURCE):
    files = {
        "patterns/demo/pattern.json": json.dumps(PATTERN), "patterns/demo/example.go": source,
        "patterns/demo/trace.go": "package main", "patterns/demo/example_test.go": "package main // ignored",
        "patterns/demo/trace-without.json": without if without is not None else trace("without"),
        "patterns/demo/trace-with.json": with_ if with_ is not None else trace("with"),
    }
    files.update(extra or {})
    return FakeTree(files)


class FakeRunner:
    """Answers go build with build_result and each `trace <scenario>` run from the outputs dict (a list per scenario)."""

    def __init__(self, outputs, build_result=(0, "")):
        self.outputs, self.build_result, self.calls = {k: list(v) for k, v in outputs.items()}, build_result, []

    def run(self, args, cwd):
        self.calls.append(args)
        return self.build_result

    def run_split(self, args, cwd):
        self.calls.append(args)
        code, out = self.outputs[args[-1]].pop(0)
        return code, out, ""


def fresh(without=None, with_=None):
    return {"without": [(0, without or trace("without"))] * 2, "with": [(0, with_ or trace("with"))] * 2}


def check(t=None, outputs=None, **kw):
    runner = FakeRunner(outputs or fresh(), **kw)
    return traces.check_tree(t or tree(), runner, "."), runner


class TracesCheckTest(unittest.TestCase):
    def test_fresh_files_pass_and_each_scenario_runs_twice(self):
        problems, runner = check()
        self.assertEqual(problems, [])
        self.assertEqual(sum(1 for c in runner.calls if c[-2:-1] == ["trace"]), 4)

    def test_example_sha_equals_the_go_fixture_value(self):
        t = FakeTree({"patterns/p/a.go": "x", "patterns/p/b.go": "yz", "patterns/p/a_test.go": "ignored"})
        self.assertEqual(traces.example_sha(t, "p"), FIXTURE_SHA)

    def test_example_sha_ignores_test_files_and_follows_the_source(self):
        self.assertEqual(traces.example_sha(tree(), "demo"), SHA)
        self.assertNotEqual(traces.example_sha(tree(source=SOURCE + "// edit\n"), "demo"), SHA)

    def test_editing_the_example_without_recording_fails(self):
        problems, _ = check(tree(source=SOURCE + "// edit\n"))
        self.assertTrue(any("example_sha256 does not match" in p for p in problems), problems)

    def test_stale_file_fails(self):
        problems, _ = check(outputs=fresh(with_=trace("with", outcome="changed")))
        self.assertEqual([p for p in problems if "stale" in p], ["patterns/demo/trace-with.json is stale; run `make trace`"])

    def test_missing_file_fails(self):
        t = tree()
        del t.files["patterns/demo/trace-with.json"]
        problems, _ = check(t)
        self.assertTrue(any("trace-with.json is missing" in p for p in problems), problems)

    def test_pattern_without_trace_go_fails(self):
        t = tree()
        del t.files["patterns/demo/trace.go"]
        problems, _ = check(t)
        self.assertTrue(any("trace.go is missing" in p for p in problems), problems)
        self.assertTrue(any("no trace.go beside" in p for p in problems), problems)

    def test_unsteady_recording_fails(self):
        outputs = fresh()
        outputs["with"] = [(0, trace("with")), (0, trace("with", outcome="other"))]
        problems, _ = check(outputs=outputs)
        self.assertTrue(any("differs between runs" in p for p in problems), problems)

    def test_failed_run_and_failed_build_fail(self):
        outputs = fresh()
        outputs["without"] = [(2, "")] * 2
        problems, _ = check(outputs=outputs)
        self.assertTrue(any("exited 2" in p for p in problems), problems)
        problems, _ = check(build_result=(1, "boom"))
        self.assertTrue(any("go build exited 1" in p for p in problems), problems)

    def bad(self, **changes):
        text = trace("with", **changes)
        problems, _ = check(tree(with_=text), outputs=fresh(with_=text))
        return problems

    def test_rules_on_the_content(self):
        steps = [{"n": 1, "at": 0, "lane": "a", "name": "mark go"}]
        cases = {
            "schema": dict(schema=2),
            "names pattern": dict(pattern="other"),
            "not in the pattern's flow": dict(stages=[{"tag": "nope", "first": 1, "last": 1}]),
            "range": dict(steps=steps, stages=[{"tag": "go", "first": 1, "last": 2}]),
            "not a lane": dict(steps=[{"n": 1, "at": 0, "lane": "zz", "name": "x"}], stages=[]),
            "n=3": dict(steps=[{"n": 3, "at": 0, "lane": "a", "name": "x"}], stages=[]),
            "has 61 steps": dict(steps=[{"n": i, "at": 0, "lane": "a", "name": "x"} for i in range(1, 62)], stages=[]),
            "characters": dict(steps=[{"n": 1, "at": 0, "lane": "a", "name": "x", "input": "y" * 2001}], stages=[]),
            "absolute path": dict(stdout="at /private/tmp/out"),
            "integers only": dict(seed=7.5),
        }
        for needle, changes in cases.items():
            with self.subTest(needle):
                self.assertTrue(any(needle in p for p in self.bad(**changes)), self.bad(**changes))

    def test_a_file_over_the_byte_cap_fails(self):
        self.assertTrue(any("bytes" in p for p in self.bad(stdout="x" * traces.MAX_BYTES)))

    def test_stray_scenario_file_fails(self):
        problems, _ = check(tree(extra={"patterns/demo/trace-partition.json": trace("partition")}))
        self.assertTrue(any("trace-partition.json is not a recorded scenario" in p for p in problems), problems)

    def test_stage_zero_must_start_at_step_one(self):
        steps = [{"n": 1, "at": 0, "lane": "a", "name": "send m"}, {"n": 2, "at": 1, "lane": "a", "name": "mark go"}]
        problems = self.bad(steps=steps, stages=[{"tag": "go", "first": 2, "last": 2}])
        self.assertTrue(any("first stage must start at step 1" in p for p in problems), problems)

    def test_stage_starts_at_its_mark_step(self):
        steps = [{"n": 1, "at": 0, "lane": "a", "name": "mark go"}, {"n": 2, "at": 1, "lane": "a", "name": "send m"}]
        problems = self.bad(steps=steps, stages=[{"tag": "go", "first": 1, "last": 1}, {"tag": "go", "first": 2, "last": 2}])
        self.assertTrue(any("does not start at a `mark go` step" in p for p in problems), problems)

    def test_leading_steps_and_window_start_are_allowed(self):
        leading = [{"n": 1, "at": 0, "lane": "a", "name": "fault-start x"}, {"n": 2, "at": 0, "lane": "a", "name": "mark go"}]
        self.assertEqual(self.bad(steps=leading, stages=[{"tag": "go", "first": 1, "last": 2}]), [])
        anchored = [{"n": 1, "at": 5, "lane": "a", "name": "send m", "note": "window start"}]
        self.assertEqual(self.bad(steps=anchored, stages=[{"tag": "go", "first": 1, "last": 1}]), [])

    def test_window_must_equal_the_patterns_trace_window(self):
        windowed = {**PATTERN, "example": {"trace_window": [0, 9]}}
        t = tree(extra={"patterns/demo/pattern.json": json.dumps(windowed)})
        problems, _ = check(t)
        self.assertTrue(any("is not the pattern's example.trace_window" in p for p in problems), problems)
        text = trace("with", window=[0, 9])
        t = tree(with_=text, extra={"patterns/demo/pattern.json": json.dumps(windowed)})
        t.files["patterns/demo/trace-without.json"] = trace("without", window=[0, 9]).encode()
        problems, _ = check(t, outputs=fresh(without=trace("without", window=[0, 9]), with_=text))
        self.assertEqual(problems, [])

    def test_unparseable_file_fails(self):
        problems, _ = check(tree(with_="{"), outputs=fresh(with_="{"))
        self.assertTrue(any("is not JSON" in p for p in problems), problems)


if __name__ == "__main__":
    unittest.main()
