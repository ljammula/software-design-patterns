import { test } from "node:test";
import assert from "node:assert/strict";
import { gradePrediction, outcomeLine, feedback, announcement, heroChoice, HERO_MIN_STEPS, startedLine, heroBlock } from "./predict.js";

const predict = {
  question: "What does the reader get?",
  options: [
    { text: "The new value", correct: false, why: "a" },
    { text: "The old value", correct: true, why: "b" },
    { text: "An error", correct: false, why: "c" },
  ],
};
const without = "without quorums (N=3 W=1 R=1)\n  write acknowledged: true\n  read returned flag=off (version 1): stale\n";

test("grading finds the one correct option", () => {
  assert.deepEqual(gradePrediction(predict, 1), { correct: true, correctIndex: 1 });
  assert.deepEqual(gradePrediction(predict, 0), { correct: false, correctIndex: 1 });
});

test("outcome line is the last non-empty line, trimmed", () => {
  assert.equal(outcomeLine(without), "read returned flag=off (version 1): stale");
  assert.equal(outcomeLine(""), "");
});

test("feedback states the prediction, the recorded outcome and one verdict word", () => {
  assert.deepEqual(feedback(predict, 0, without), {
    predicted: "You predicted: The new value.",
    recorded: "The recorded run: read returned flag=off (version 1): stale.",
    verdict: "Not this time",
    correct: false,
  });
  assert.equal(feedback(predict, 1, without).verdict, "Right");
});

test("announcement joins the three parts", () => {
  assert.equal(
    announcement(predict, 0, without),
    "You predicted: The new value. The recorded run: read returned flag=off (version 1): stale. Not this time.",
  );
  assert.match(announcement(predict, 1, without), /\. Right\.$/);
});

test("hero picks the first unanswered pattern in order", () => {
  assert.equal(heroChoice(["a", "b", "c"], { a: {} }, null), "b");
  assert.equal(heroChoice(["a", "b"], {}, "b"), "a");
});

test("hero with every prediction answered picks the due card's pattern, else the first", () => {
  assert.equal(heroChoice(["a", "b"], { a: {}, b: {} }, "b"), "b");
  assert.equal(heroChoice(["a", "b"], { a: {}, b: {} }, "zzz"), "a");
  assert.equal(heroChoice(["a", "b"], { a: {}, b: {} }, null), "a");
  assert.equal(heroChoice([], {}, null), null);
});

test("started line reads the counts", () => {
  assert.equal(startedLine(1, 14), "1 of 14 patterns started.");
  assert.equal(startedLine(0, 1), "0 of 1 pattern started.");
});

function h(tag, attrs, ...children) {
  return { tag, attrs: attrs || {}, children: children.flat().filter((c) => c != null && c !== false) };
}
const walk = (node, out = []) => {
  if (typeof node === "string") return out;
  out.push(node);
  node.children.forEach((c) => walk(c, out));
  return out;
};
const allText = (node) => (typeof node === "string" ? node : (node.attrs.text || "") + node.children.map(allText).join(""));
const has = (nodes, cls) => nodes.filter((n) => String(n.attrs.class || "").split(" ").includes(cls));

const full = {
  id: "full", title: "Full", lanes: ["writer", "reader", "r1"],
  predict: { question: "Q one?", options: [], why_prompt: "Why so?", why_answer: "Because." },
  run: { command: "go run ./patterns/full", setup: ["setup a", "setup b"], without: "without x\n  bad", with: "with x\n  good", conclusion: ["done"] },
};
const bare = {
  id: "bare", title: "Bare", lanes: ["a"],
  predict: { question: "Q two?", options: [] },
  run: { command: "go run ./patterns/bare", setup: [], without: "without y", with: "with y", conclusion: [] },
};

test("hero block carries everything the first pattern's hero has, from the unit's own data", () => {
  const nodes = walk(h("div", {}, heroBlock(h, full)));
  assert.deepEqual(has(nodes, "cell").map(allText), ["writer", "reader", "r1"]);
  assert.equal(allText(has(nodes, "setup")[0]), "setup a\n\nsetup b");
  assert.equal(allText(has(nodes, "predict-q")[0]), "Q one?");
  assert.equal(allText(has(nodes, "without")[0]), "without x\n  bad");
  assert.equal(allText(has(nodes, "with").filter((n) => n.tag === "pre")[0]), "with x\n  good");
  assert.equal(allText(has(nodes, "conclusion")[0]), "done");
  assert.equal(nodes.find((n) => n.tag === "code").children[0], "go run ./patterns/full");
  assert.equal(allText(nodes.find((n) => n.tag === "summary")), "Why so?");
  const links = nodes.filter((n) => n.tag === "a").map((n) => n.attrs.href);
  assert.deepEqual(links, ["#u-full", "#u-full"]);
  assert.equal(has(nodes, "live").length, 1);
  assert.equal(has(nodes, "predict").length, 1);
});

test("hero block leaves out what a pattern does not have, and keeps nothing from another", () => {
  const nodes = walk(h("div", {}, heroBlock(h, bare)));
  assert.equal(has(nodes, "setup").length, 0);
  assert.equal(has(nodes, "conclusion").length, 0);
  assert.equal(nodes.filter((n) => n.tag === "summary").length, 0);
  assert.equal(nodes.find((n) => n.tag === "code").children[0], "go run ./patterns/bare");
  assert.deepEqual(has(nodes, "cell").map(allText), ["a"]);
  assert.ok(!JSON.stringify(nodes).includes("Q one?"));
});

test("the hero prefers a pattern whose without run has enough steps", () => {
  const counts = { a: 3, b: HERO_MIN_STEPS, c: 40 };
  assert.equal(heroChoice(["a", "b", "c"], {}, null, counts), "b");
  assert.equal(heroChoice(["a", "b", "c"], { b: {} }, null, counts), "c");
  assert.equal(heroChoice(["a", "b"], { b: {} }, null, { a: 2, b: 9 }), "a");
  assert.equal(heroChoice(["a", "b"], { a: {}, b: {} }, null, { a: 2, b: 9 }), "b");
  assert.equal(heroChoice(["a", "b"], { a: {}, b: {} }, "a", { a: 2, b: 9 }), "a");
  assert.equal(heroChoice(["a", "b"], {}, null, { a: 2, b: 3 }), "a");
});
