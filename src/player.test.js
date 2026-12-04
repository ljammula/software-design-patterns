import test from "node:test";
import assert from "node:assert/strict";
import {
  startState, move, first, last, atFirst, atLast, currentStep, positionText, stageLabel, sameStageIndex, toggle,
  stepKey, sentenceHidden, rawFields,
} from "./player.js";

function step(n, stage, extra) {
  return { n, at: n * 10, lane: "a", kind: "mark", name: "mark x", text: "step " + n, stage, ...extra };
}

const traces = {
  without: {
    stages: [{ tag: "put", label: "Put", first: 1, last: 2 }, { tag: "write", label: "Write", first: 3, last: 3 },
      { tag: "put", label: "Put again", first: 4, last: 5 }],
    steps: [step(1, 0), step(2, 0), step(3, 1), step(4, 2), step(5, 2)],
  },
  with: {
    stages: [{ tag: "put", label: "Put", first: 1, last: 1 }, { tag: "log", label: "Log", first: 2, last: 3 },
      { tag: "write", label: "Write", first: 4, last: 4 }, { tag: "put", label: "Put again", first: 5, last: 6 }],
    steps: [step(1, 0), step(2, 1), step(3, 1), step(4, 2), step(5, 3), step(6, 3)],
  },
};

test("start state is the without run at the first step; an unknown scenario falls back to it", () => {
  assert.deepEqual(startState(), { scenario: "without", index: 0 });
  assert.deepEqual(startState("with"), { scenario: "with", index: 0 });
  assert.deepEqual(startState("nope"), { scenario: "without", index: 0 });
});

test("next and previous stop at the bounds", () => {
  let s = startState();
  assert.equal(atFirst(s), true);
  assert.equal(move(s, traces, -1).index, 0);
  for (let i = 0; i < 10; i++) s = move(s, traces, 1);
  assert.equal(s.index, 4);
  assert.equal(atLast(s, traces), true);
  assert.equal(move(s, traces, 1).index, 4);
  assert.equal(move(s, traces, -1).index, 3);
});

test("first and last jump to the ends", () => {
  const s = startState();
  assert.equal(last(s, traces).index, 4);
  assert.equal(first(last(s, traces)).index, 0);
});

test("position and stage text follow the current step", () => {
  const s = move(startState(), traces, 2);
  assert.equal(positionText(s, traces), "Step 3 of 5");
  assert.equal(stageLabel(s, traces), "Write");
  assert.equal(currentStep(s, traces).n, 3);
});

test("toggling lands on the first step of the same stage", () => {
  const s = { scenario: "without", index: 2 };
  const other = toggle(s, traces, "with");
  assert.equal(other.scenario, "with");
  assert.equal(currentStep(other, traces).n, 4);
  assert.equal(stageLabel(other, traces), "Write");
  assert.equal(toggle(other, traces).scenario, "without");
});

test("toggling from the middle of a stage goes to the first step of the matching stage", () => {
  const s = { scenario: "without", index: 4 };
  assert.equal(currentStep(toggle(s, traces, "with"), traces).n, 5);
});

test("a repeated tag matches the same occurrence", () => {
  assert.equal(sameStageIndex(traces.without, 3, traces.with), 4);
  assert.equal(sameStageIndex(traces.with, 4, traces.without), 3);
});

test("a stage the other run lacks falls back to the closest earlier stage it has", () => {
  assert.equal(sameStageIndex(traces.with, 2, traces.without), 0);
});

test("a run with nothing in common starts at its first step", () => {
  const odd = { stages: [{ tag: "zzz", label: "Z", first: 1, last: 1 }], steps: [step(1, 0)] };
  assert.equal(sameStageIndex(traces.without, 2, odd), 0);
});

test("toggling to the current run or an unknown one changes nothing", () => {
  const s = { scenario: "without", index: 2 };
  assert.equal(toggle(s, traces, "without"), s);
  assert.equal(toggle(s, traces, "other"), s);
});

test("faded mode hides every sentence after the first until it is asked for", () => {
  const s0 = startState();
  const s1 = move(s0, traces, 1);
  assert.equal(sentenceHidden(false, s1, null), false);
  assert.equal(sentenceHidden(true, s0, null), false);
  assert.equal(sentenceHidden(true, s1, null), true);
  assert.equal(sentenceHidden(true, s1, stepKey(s1)), false);
  assert.equal(sentenceHidden(true, move(s1, traces, 1), stepKey(s1)), true);
  assert.equal(sentenceHidden(true, toggle({ scenario: "without", index: 2 }, traces, "with"), stepKey(s1)), true);
});

test("raw fields list the recorded fields that are present", () => {
  assert.deepEqual(rawFields(step(2, 0)).map((r) => r[0]), ["step", "at", "lane", "name"]);
  const full = rawFields(step(2, 0, { to: "b", input: "{1}" }));
  assert.deepEqual(full.slice(-2), [["to", "b"], ["input", "{1}"]]);
});

import { readFileSync } from "node:fs";
import { sentence, messageWords } from "./player.js";

const shared = JSON.parse(readFileSync(new URL("../tests/fixtures/sentences.json", import.meta.url), "utf8"));

test("step sentences match the shared cases (the Python builder is held to the same file)", () => {
  for (const c of shared.cases) assert.equal(sentence(c.step, shared.stages), c.text, c.step.name);
});

test("message words split camel case, drop the package and spell out short forms", () => {
  assert.equal(messageWords("main.writeReq"), "write request");
  assert.equal(messageWords("main.ack"), "acknowledgement");
  assert.equal(messageWords("acquire"), "acquire");
});

test("a mark names its stage by the tag; an unknown tag shows as itself", () => {
  assert.equal(sentence({ lane: "x", name: "mark put" }, shared.stages), "Stage begins: A client puts a value");
  assert.equal(sentence({ lane: "x", name: "mark zzz" }, shared.stages), "Stage begins: zzz");
});
