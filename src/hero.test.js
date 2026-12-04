import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as H from "./hero.js";
import { heroChoice, HERO_MIN_STEPS } from "./predict.js";

function trace(stageSizes) {
  const steps = [];
  const stages = [];
  let n = 1;
  stageSizes.forEach((size, i) => {
    stages.push({ tag: "s" + i, label: "S" + i, first: n, last: n + size - 1 });
    for (let k = 0; k < size; k++) steps.push({ n: n++ });
  });
  return { steps, stages };
}

const T = trace([3, 4, 2]); // 9 steps; the final stage starts at step 8, so the gate is step 7 (index 6)

test("the gate is the last step before the final stage", () => {
  assert.equal(H.gateIndex(T), 6);
});

test("a run with one stage holds one step short of the end", () => {
  assert.equal(H.gateIndex(trace([5])), 3);
  assert.equal(H.gateIndex(trace([1])), 0);
});

test("a final stage the window cut off falls back to one step short of the end", () => {
  const cut = { steps: [{ n: 5 }, { n: 6 }, { n: 7 }], stages: [{ first: 1, last: 4 }, { first: 8, last: 9 }] };
  assert.equal(H.gateIndex(cut), 1);
});

test("start: normal, reduced motion and already answered", () => {
  assert.deepEqual(H.start(T, false, false), { index: 0, gate: 6, last: 8, open: false, playing: false });
  assert.equal(H.start(T, true, false).index, 6);
  const done = H.start(T, false, true);
  assert.equal(done.index, 8);
  assert.equal(done.open, true);
});

test("press plays, tick advances one step and holds at the gate", () => {
  let s = H.press(H.start(T, false, false), false);
  assert.equal(s.playing, true);
  for (let i = 0; i < 20; i++) s = H.tick(s);
  assert.equal(s.index, 6);
  assert.equal(s.playing, false);
  assert.equal(H.controlLabel(s, false), "Replay");
});

test("tick does nothing while paused", () => {
  const s = H.start(T, false, false);
  assert.equal(H.tick(s), s);
});

test("labels: Play at the start, Pause while playing, Replay at the limit", () => {
  const s = H.start(T, false, false);
  assert.equal(H.controlLabel(s, false), "Play");
  assert.equal(H.controlLabel(H.press(s, false), false), "Pause");
  assert.equal(H.controlLabel({ ...s, index: 6 }, false), "Replay");
});

test("a pause keeps the shown step, the next press plays on from it", () => {
  let s = H.press(H.start(T, false, false), false);
  s = H.tick(H.tick(s));
  s = H.press(s, false);
  assert.equal(s.playing, false);
  assert.equal(s.index, 2);
  assert.equal(H.press(s, false).index, 2);
});

test("replay at the limit starts over from the first step", () => {
  const s = H.press({ ...H.start(T, false, false), index: 6 }, false);
  assert.equal(s.index, 0);
  assert.equal(s.playing, true);
});

test("engage opens the gate and plays on to the end", () => {
  let s = H.engage({ ...H.start(T, false, false), index: 6 }, false);
  assert.equal(s.playing, true);
  s = H.tick(H.tick(s));
  assert.equal(s.index, 8);
  assert.equal(s.playing, false);
  assert.equal(H.finished(s), true);
});

test("engage while reduced does not play", () => {
  const s = H.engage(H.start(T, true, false), true);
  assert.equal(s.playing, false);
  assert.equal(s.open, true);
});

test("engage on a run already at its end finishes at once", () => {
  const s = H.engage({ ...H.start(T, false, false), index: 8 }, false);
  assert.equal(s.playing, false);
  assert.equal(H.finished(s), true);
});

test("reduced motion: Step is held at the gate until engaged, then steps by hand", () => {
  let s = H.start(T, true, false);
  assert.equal(H.controlLabel(s, true), "Step");
  assert.equal(H.controlDisabled(s, true), true);
  assert.equal(H.press(s, true), s);
  s = H.engage(s, true);
  assert.equal(H.controlDisabled(s, true), false);
  s = H.press(s, true);
  assert.equal(s.index, 7);
  s = H.press(s, true);
  assert.equal(H.finished(s), true);
  assert.equal(H.controlDisabled(s, true), true);
});

test("pause stops a playing run and keeps the shown step", () => {
  const playing = { ...H.start(T, false, false), index: 2, playing: true };
  const s = H.pause(playing);
  assert.equal(s.playing, false);
  assert.equal(s.index, 2);
  const idle = H.start(T, false, false);
  assert.equal(H.pause(idle), idle);
});

test("the clock runs only when playing, on screen and in a visible tab", () => {
  const playing = { ...H.start(T, false, false), playing: true };
  const env = { onScreen: true, tabVisible: true };
  assert.equal(H.running(playing, env), true);
  assert.equal(H.running(playing, { ...env, onScreen: false }), false);
  assert.equal(H.running(playing, { ...env, tabVisible: false }), false);
  assert.equal(H.running(H.start(T, false, false), env), false);
});

test("positionText counts over the whole run", () => {
  assert.equal(H.positionText({ ...H.start(T, false, false), index: 2 }), "Step 3 of 9");
});

test("phase names where the run is", () => {
  const s = H.start(T, false, false);
  assert.equal(H.phase(s), "paused");
  assert.equal(H.phase(H.press(s, false)), "playing");
  assert.equal(H.phase({ ...s, index: 6 }), "gate");
  assert.equal(H.phase({ ...s, index: 6, open: true }), "paused");
  assert.equal(H.phase(H.start(T, false, true)), "done");
  assert.equal(H.phase(H.start(T, true, false)), "gate");
});

test("the reveal waits only while an opened run plays on", () => {
  const s = H.start(T, false, false);
  assert.equal(H.holdsReveal(s), false);
  assert.equal(H.holdsReveal(H.engage({ ...s, index: 6 }, false)), true);
  assert.equal(H.holdsReveal(H.pause(H.engage({ ...s, index: 6 }, false))), false);
  assert.equal(H.holdsReveal(H.start(T, false, true)), false);
  assert.equal(H.holdsReveal(H.engage(H.start(T, true, false), true)), false);
});

// The cases tests/test_hero_run.py runs against render_hero_run.py.
const FIXTURE = JSON.parse(readFileSync(new URL("../tests/fixtures/hero_gate.json", import.meta.url), "utf8"));

test("the gate matches the shared fixture", () => {
  for (const c of FIXTURE.gates) assert.equal(H.gateIndex(trace(c.stage_sizes)), c.gate, JSON.stringify(c));
});

test("the hero pick and its step floor match the shared fixture", () => {
  assert.equal(HERO_MIN_STEPS, FIXTURE.hero_min_steps);
  for (const c of FIXTURE.choices) {
    const ids = Object.keys(c.counts).sort();
    assert.equal(heroChoice(ids, {}, null, c.counts), c.expect, JSON.stringify(c));
  }
});
