import { test } from "node:test";
import assert from "node:assert/strict";
import { learnPromptBlock, pitchBlock, walkthroughBlock, walkthroughTitle } from "./explain.js";

function h(tag, attrs, ...children) {
  return { tag, attrs: attrs || {}, children: children.flat().filter((c) => c != null) };
}
const texts = (node) =>
  typeof node === "string" ? [node] : [node.attrs.text, ...node.children.flatMap(texts)].filter((t) => t !== undefined);

const explain = { minutes: 7.5, steps: [{ title: "Follow the flow", minutes: 0.5 }, { title: "Check yourself", minutes: 1.5 }] };

test("title shows the total minutes", () => {
  assert.equal(walkthroughTitle(explain), "Explain it in 10 minutes (about 7.5 min)");
});

test("walkthrough lists each step in order with its minutes", () => {
  const list = walkthroughBlock(h, explain);
  assert.equal(list.tag, "ol");
  assert.deepEqual(list.children.map((li) => texts(li).join("")), ["Follow the flow (0.5 min)", "Check yourself (1.5 min)"]);
});

test("prompt goes in as text with the page's copy button", () => {
  const prompt = "Teach me <b>this</b>";
  let copied;
  const block = learnPromptBlock(h, prompt, (el, text) => { copied = [el.attrs.text, text]; return h("button", {}, "Copy"); });
  assert.deepEqual(copied, [prompt, prompt]);
  assert.ok(texts(block).includes(prompt));
});

test("pitch block shows the prompt and one labelled checkbox per rubric line", () => {
  const block = pitchBlock(h, { prompt: "Explain it.", rubric: ["one", "two"] }, "p1");
  const all = [];
  const walk = (n) => { if (typeof n !== "string") { all.push(n); n.children.forEach(walk); } };
  walk(block);
  const boxes = all.filter((n) => n.tag === "input");
  const labels = all.filter((n) => n.tag === "label");
  assert.deepEqual(boxes.map((b) => b.attrs.id), ["p1-0", "p1-1"]);
  assert.deepEqual(labels.map((l) => [l.attrs.for, l.attrs.text]), [["p1-0", "one"], ["p1-1", "two"]]);
  assert.ok(texts(block).includes("Explain it."));
});
