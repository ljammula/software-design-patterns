import json
import re
import unittest

import diagram
from checks.format_lint import _long_spans
import trace_view
from helpers import FakeTree, ROOT

LANES = [{"name": "a", "kind": "client"}, {"name": "b", "kind": "node"}, {"name": "c", "kind": "storage"}]
FLOW = [{"tag": "put", "label": "A client puts a value"}, {"tag": "read", "label": "A client reads it back"}]
STEPS = [
    {"n": 1, "at": 0, "lane": "a", "name": "mark put"},
    {"n": 2, "at": 0, "lane": "a", "name": "send main.putReq", "to": "b", "input": "{1}"},
    {"n": 3, "at": 4, "lane": "a", "name": "fault-start partition", "to": "b"},
    {"n": 4, "at": 5, "lane": "b", "name": "drop main.putResp", "to": "a"},
    {"n": 5, "at": 9, "lane": "a", "name": "fault-end partition", "to": "b"},
    {"n": 6, "at": 9, "lane": "b", "name": "mark read"},
    {"n": 7, "at": 12, "lane": "b", "name": "deliver main.getReq", "to": "c", "input": "{}", "note": "late"},
    {"n": 8, "at": 20, "lane": "c", "name": "crash"},
]
TRACE = {"steps": STEPS, "stages": [{"tag": "put", "first": 1, "last": 5}, {"tag": "read", "first": 6, "last": 8}]}


def svg(trace=TRACE):
    labels = trace_view.stage_labels(trace, FLOW)
    return diagram.render_sequence("u", "with", trace, LANES, labels, trace_view.sentences_of(trace, FLOW))


class DiagramTest(unittest.TestCase):
    def test_one_group_per_step_with_unique_ids(self):
        out = svg()
        ids = re.findall(r'<g class="st [^"]*" id="([^"]+)" data-step="(\d+)"', out)
        self.assertEqual([i for i, _ in ids], [f"u-with-s{n}" for n in range(1, 9)])
        self.assertEqual(len({i for i, _ in ids}), 8)

    def test_arrows_match_message_steps(self):
        out = svg()
        shafts = len(re.findall(r'<line class="shaft', out))
        messages = sum(1 for s in STEPS if diagram.step_kind(s) in diagram.MESSAGE_KINDS)
        self.assertEqual(shafts, messages)
        self.assertEqual(messages, 3)

    def test_dropped_message_is_dashed_with_a_cross_and_others_are_not(self):
        out = svg()
        self.assertEqual(len(re.findall(r'class="shaft dashed"', out)), 1)
        group = re.search(r'<g class="st drop".*?</g>', out, re.S).group(0)
        self.assertIn("shaft dashed", group)
        self.assertIn('class="cross"', group)
        for kind in ("send", "deliver"):
            for group in re.findall(rf'<g class="st {kind}".*?</g>', out, re.S):
                self.assertNotIn("dashed", group)

    def test_stage_bands_match_stages(self):
        out = svg()
        self.assertEqual(len(re.findall(r'class="band band-', out)), len(TRACE["stages"]))
        self.assertIn("A client puts a value", out)
        self.assertIn("A client reads it back", out)

    def test_a_fault_span_covers_its_lane_from_start_to_end(self):
        spans = re.findall(r'<rect class="fault"', svg())
        self.assertEqual(len(spans), 2)  # lanes a and b

    def test_every_arrow_has_a_title_for_screen_readers(self):
        out = svg()
        self.assertEqual(len(re.findall(r"<title>", out)), len(STEPS))
        self.assertIn("<title>a sends put request to b, input {1}.</title>", out)

    def test_no_network_token_and_no_namespace(self):
        out = svg()
        self.assertNotIn("://", out)
        self.assertNotIn("xmlns", out)
        self.assertTrue(out.startswith("<svg ") and out.count("viewBox=") == 2)
        self.assertNotIn("<script", out)

    def test_a_lane_name_and_gutter_time_are_shown(self):
        out = svg()
        for name in ("a", "b", "c"):
            self.assertIn(f">{name}</text>", out)
        self.assertIn(">20 ms</text>", out)
        self.assertEqual(out.count(">9 ms</text>"), 1)  # written where it changes

    def test_text_is_escaped(self):
        trace = {"steps": [{"n": 1, "at": 0, "lane": "a", "name": "mark put"}], "stages": [{"tag": "put", "first": 1, "last": 1}]}
        out = diagram.render_sequence("u", "with", trace, LANES, ["<b>x</b>"], {1: "a & b"})
        self.assertNotIn("<b>", out)
        self.assertIn("a &amp; b", out)

    def test_lane_header_is_its_own_svg_with_every_lane_and_kind_shape(self):
        out = svg()
        head = re.search(r'<svg class="seq-head".*?</svg>', out, re.S).group(0)
        for name in ("a", "b", "c"):
            self.assertIn(f">{name}</text>", head)
        self.assertEqual(len(re.findall(r'class="shape"', head)), 3)
        self.assertEqual(len(re.findall(r'class="shape"', out)), 3)  # none in the body
        self.assertEqual(len(re.findall(r'class="life"', out)), 3)

    def test_stage_labels_are_drawn_last_on_opaque_chips(self):
        out = svg()
        labels = [m.start() for m in re.finditer(r'class="band-label"', out)]
        self.assertEqual(len(labels), 2)
        self.assertEqual(len(re.findall(r'class="chip chip-', out)), 2)
        last_arrow = out.rindex('class="shaft')
        last_fault = out.rindex('class="fault"')
        self.assertTrue(all(pos > last_arrow and pos > last_fault for pos in labels))
        self.assertTrue(all(m.start() > last_fault for m in re.finditer(r'class="chip chip-', out)))

    def test_time_gutter_names_every_row_whose_time_differs_from_the_row_above(self):
        out = svg()
        shown = re.findall(r">(\d+) ms</text>", out)
        expected, last = [], None
        for step in STEPS:
            if step["at"] != last:
                expected.append(str(step["at"]))
                last = step["at"]
        self.assertEqual(shown, expected)
        self.assertEqual(shown[0], "0")

    def test_message_words(self):
        self.assertEqual(diagram.message_words("main.writeReq"), "write request")
        self.assertEqual(diagram.message_words("main.ack"), "acknowledgement")


class RealTraceTest(unittest.TestCase):
    """Every written pattern's two traces draw without error, with one arrow per message step."""

    def test_all_patterns(self):
        tree = FakeTree({p.relative_to(ROOT).as_posix(): p.read_bytes() for p in (ROOT / "patterns").glob("*/*.json")})
        loaded = trace_view.load_traces(tree)
        self.assertGreaterEqual(len(loaded), 4)
        for pid, pair in loaded.items():
            pattern = json.loads(tree.read_bytes(f"patterns/{pid}/pattern.json"))
            for scenario, trace in pair.items():
                out = trace_view.render_scenario(pattern, scenario, trace)
                self.assertNotIn("://", out, pid)
                self.assertEqual(_long_spans(out), [], pid)  # the format lint counts words between quotes
                messages = sum(1 for s in trace["steps"] if diagram.step_kind(s) in diagram.MESSAGE_KINDS)
                self.assertEqual(len(re.findall(r'<line class="shaft', out)), messages, pid)
                self.assertEqual(len(re.findall(r'class="band band-', out)), len(trace["stages"]), pid)
                ids = re.findall(r'<g class="st [^"]*" id="([^"]+)"', out)
                self.assertEqual(len(ids), len(set(ids)), pid)
                self.assertEqual(len(ids), len(trace["steps"]), pid)


class TraceViewTest(unittest.TestCase):
    pattern = {"id": "u", "flow": FLOW, "lanes": LANES}

    def pair(self, window=None):
        extra = {"window": window} if window else {}
        return {"u": {"without": {**TRACE, **extra}, "with": {**TRACE, **extra}}}

    def test_sentences_in_plain_words(self):
        texts = trace_view.sentences_of(TRACE, FLOW)
        self.assertEqual(texts[2], "a sends put request to b, input {1}.")
        self.assertEqual(texts[4], "b's put response to a is lost.")
        self.assertEqual(texts[6], "Stage begins: A client reads it back")
        self.assertEqual(texts[7], "c receives get request from b, input {}. Note: late.")
        self.assertEqual(texts[8], "c crashes.")

    def test_sentences_match_the_shared_cases_that_the_node_tests_also_read(self):
        shared = json.loads((ROOT / "tests" / "fixtures" / "sentences.json").read_text(encoding="utf-8"))
        labels = {s["tag"]: s["label"] for s in shared["stages"]}
        for case in shared["cases"]:
            self.assertEqual(trace_view.sentence(case["step"], labels), case["text"], case["step"]["name"])

    def test_caption_names_the_window_only_when_there_is_one(self):
        self.assertIn("The whole run", trace_view.render_trace(self.pattern, self.pair()))
        self.assertIn("Showing 30-60 ms of the run.", trace_view.render_trace(self.pattern, self.pair([30, 60])))

    def test_without_is_shown_first_and_both_have_a_list(self):
        out = trace_view.render_trace(self.pattern, self.pair())
        self.assertLess(out.index('data-scenario="without"'), out.index('data-scenario="with"'))
        self.assertEqual(out.count('<ol class="trace-list">'), 2)
        self.assertEqual(out.count('<svg class="seq '), 2)
        self.assertEqual(out.count('<svg class="seq-head"'), 2)
        self.assertEqual(out.count('class="seq-legend"'), 1)

    def test_list_holds_every_sentence_under_its_stage(self):
        out = trace_view.render_sentence_list(TRACE, FLOW)
        self.assertEqual(out.count("<li>"), len(STEPS) + len(TRACE["stages"]))
        self.assertLess(out.index("A client puts a value"), out.index("c crashes."))

    def test_no_traces_no_markup_and_no_data(self):
        self.assertEqual(trace_view.render_trace(self.pattern, {}), "")
        self.assertIsNone(trace_view.traces_payload(self.pattern, {}))

    def test_payload_has_only_what_the_player_needs(self):
        data = trace_view.traces_payload(self.pattern, self.pair([30, 60]))
        step = data["with"]["steps"][1]
        self.assertEqual(set(step), {"n", "at", "lane", "kind", "name", "stage", "to", "input"})
        self.assertEqual(step["stage"], 0)
        self.assertEqual(data["with"]["steps"][5]["stage"], 1)
        self.assertEqual(data["with"]["stages"][1], {"tag": "read", "label": "A client reads it back", "first": 6, "last": 8})
        self.assertEqual(data["with"]["window"], [30, 60])

    def test_page_embeds_the_trace_and_markup_only_for_patterns_that_have_one(self):
        import build
        from helpers import site_tree
        steps = [{"n": 1, "at": 0, "lane": "sender", "name": "mark send"},
                 {"n": 2, "at": 1, "lane": "sender", "name": "send main.ping", "to": "gateway"}]
        doc = json.dumps({"steps": steps, "stages": [{"tag": "send", "first": 1, "last": 2}]})
        extra = {f"patterns/alpha/trace-{s}.json": doc for s in ("without", "with")}
        files = build.build_files(site_tree(extra))
        page = files["p/alpha.html"]

        def unit_of(html):
            return json.loads(re.search(r'id="sdp-data"[^>]*>(.*?)</script>', html, re.S).group(1))["units"][0]

        self.assertEqual(unit_of(page)["trace"]["with"]["steps"][1]["to"], "gateway")
        self.assertNotIn("trace", unit_of(files["p/beta.html"]))
        self.assertNotIn("trace", unit_of(files["index.html"]))
        self.assertNotIn('class="trace block"', files["index.html"])
        self.assertEqual(page.count('class="trace block"'), 1)
        self.assertIn('data-pattern="alpha"', re.search(r'<div class="trace block"[^>]*>', page).group(0))

    def test_unparseable_trace_is_skipped(self):
        self.assertIsNone(trace_view.parse_trace(b"{"))
        self.assertIsNone(trace_view.parse_trace(b"[]"))


if __name__ == "__main__":
    unittest.main()
