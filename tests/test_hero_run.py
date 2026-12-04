import json
import unittest

from helpers import ROOT  # noqa: F401  (puts the repo root on sys.path)
import render_hero_run as hero


def trace(sizes):
    steps, stages, n = [], [], 1
    for i, size in enumerate(sizes):
        stages.append({"tag": f"s{i}", "first": n, "last": n + size - 1})
        for _ in range(size):
            steps.append({"n": n, "at": n * 10, "lane": "a", "name": "mark x", "stage": i})
            n += 1
    return {"steps": steps, "stages": stages}


def pattern(pid, steps):
    return {"id": pid, "title": pid, "lanes": [{"name": "a", "kind": "node"}], "flow": [{"tag": f"s{i}", "label": f"S{i}"} for i in range(3)],
            "_steps": steps}


class GateTest(unittest.TestCase):
    def test_gate_is_the_step_before_the_final_stage(self):
        self.assertEqual(hero.gate_index(trace([3, 4, 2])), 6)

    def test_single_stage_holds_one_short_of_the_end(self):
        self.assertEqual(hero.gate_index(trace([5])), 3)

    def test_tiny_run_never_goes_below_zero(self):
        self.assertEqual(hero.gate_index(trace([1])), 0)


FIXTURE = json.loads((ROOT / "tests" / "fixtures" / "hero_gate.json").read_text())


class SharedFixtureTest(unittest.TestCase):
    """The same cases are run against src/hero.js and src/predict.js in src/hero.test.js."""

    def test_gates(self):
        for case in FIXTURE["gates"]:
            self.assertEqual(hero.gate_index(trace(case["stage_sizes"])), case["gate"], case)

    def test_hero_min_steps(self):
        self.assertEqual(hero.HERO_MIN_STEPS, FIXTURE["hero_min_steps"])

    def test_choices(self):
        for case in FIXTURE["choices"]:
            ids = sorted(case["counts"])
            traces = {i: {"without": trace([case["counts"][i]] if case["counts"][i] else []), "with": trace([1])} for i in ids}
            self.assertEqual(hero.hero_pattern([pattern(i, 0) for i in ids], traces)["id"], case["expect"], case)


class MirrorTest(unittest.TestCase):
    def test_min_steps_matches_the_script(self):
        import re
        source = (ROOT / "src" / "predict.js").read_text()
        self.assertEqual(int(re.search(r"HERO_MIN_STEPS = (\d+)", source).group(1)), hero.HERO_MIN_STEPS)


class ChoiceTest(unittest.TestCase):
    def traces(self, **sizes):
        return {pid: {"without": trace(s), "with": trace(s)} for pid, s in sizes.items()}

    def test_first_pattern_with_enough_steps(self):
        ps = [pattern("a", 0), pattern("b", 0), pattern("c", 0)]
        t = self.traces(a=[2], b=[3, 3], c=[10])
        self.assertEqual(hero.hero_pattern(ps, t)["id"], "b")

    def test_falls_back_to_the_first_pattern(self):
        ps = [pattern("a", 0), pattern("b", 0)]
        self.assertEqual(hero.hero_pattern(ps, self.traces(a=[2], b=[3]))["id"], "a")
        self.assertEqual(hero.hero_pattern(ps, None)["id"], "a")


if __name__ == "__main__":
    unittest.main()
