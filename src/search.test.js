import test from "node:test";
import assert from "node:assert/strict";
import { plannedLine, rank, statusText } from "./search.js";

const units = [
  { id: "a_plain", title: "Plain", aliases: [], canonical: "", summary: "", problem: "guard loop here", use_when: "" },
  { id: "b_sum", title: "Beta", aliases: [], canonical: "", summary: "a loop of steps", problem: "", use_when: "" },
  { id: "c_can", title: "Gamma", aliases: [], canonical: "loop canon", summary: "", problem: "", use_when: "" },
  { id: "human_in_the_loop", title: "Approval", aliases: ["HITL"], canonical: "", summary: "", problem: "", use_when: "" },
  { id: "e_title", title: "Loop runner", aliases: [], canonical: "", summary: "", problem: "", use_when: "" },
];

test("tiers: title prefix 10 > title/alias/id/canonical substring 4 > summary 2 > problem 1", () => {
  // e_title 10 (title prefix); c_can 4 (canonical) and human_in_the_loop 4 (id substring) tie in input order; b_sum 2; a_plain 1
  assert.deepEqual(rank("loop", units), ["e_title", "c_can", "human_in_the_loop", "b_sum", "a_plain"]);
});

test("id matches with underscores as spaces", () => {
  assert.deepEqual(rank("human loop", units), ["human_in_the_loop"]);
  assert.deepEqual(rank("in the", units), ["human_in_the_loop"]);
});

test("alias prefix scores 8", () => {
  assert.deepEqual(rank("hit", units), ["human_in_the_loop"]);
});

test("a title prefix beats an alias prefix", () => {
  const us = [
    { id: "prompt_injection_defences", title: "Prompt injection defences", aliases: ["plan-then-execute"] },
    { id: "planning", title: "Planning", aliases: [] },
  ];
  assert.deepEqual(rank("plan", us), ["planning", "prompt_injection_defences"]); // 10 vs 8
});

test("every token must match (AND)", () => {
  assert.deepEqual(rank("loop runner", units), ["e_title"]);
  assert.deepEqual(rank("loop zzz", units), []);
});

test("scores add across tokens", () => {
  const us = [
    { id: "x", title: "Aa", summary: "foo bar" },
    { id: "y", title: "Foo", summary: "bar" },
  ];
  assert.deepEqual(rank("foo bar", us), ["y", "x"]); // y: 10+2, x: 2+2
});

test("ties keep input order", () => {
  const us = [{ id: "p", title: "Zed" }, { id: "q", title: "Zed" }, { id: "r", title: "Zed" }];
  assert.deepEqual(rank("zed", us), ["p", "q", "r"]);
});

test("empty or blank query returns every id in order", () => {
  const ids = units.map((u) => u.id);
  assert.deepEqual(rank("", units), ids);
  assert.deepEqual(rank("   ", units), ids);
});

test("missing, null and non-string fields do not throw", () => {
  const us = [
    { id: "m", title: null, aliases: null, canonical: 5, summary: ["x"], problem: undefined },
    { id: "n", title: "Match", aliases: [1, null, "alt"], use_when: {} },
  ];
  assert.deepEqual(rank("match", us), ["n"]);
  assert.deepEqual(rank("alt", us), ["n"]);
  assert.deepEqual(rank("m", us), ["n", "m"]); // n: title prefix 10; m: id prefix 8
});

test("query is case-insensitive", () => {
  assert.deepEqual(rank("HUMAN LOOP", units), ["human_in_the_loop"]);
});

test("statusText", () => {
  assert.equal(statusText(41, 41, "X"), "41 patterns");
  assert.equal(statusText(7, 41, "Reflection"), "7 of 41 patterns; top match: Reflection");
  assert.equal(statusText(0, 41, ""), "No pattern matches");
});

test("planned titles rank like written ones and are named as planned", () => {
  const planned = [
    { id: "leases", title: "Leases" },
    { id: "lsm_tree", title: "Log-structured merge tree" },
  ];
  assert.deepEqual(rank("lease", planned), ["leases"]);
  assert.deepEqual(rank("merge", planned), ["lsm_tree"]);
  assert.equal(plannedLine(["Leases", "Fencing tokens"]), "Planned, not written yet: Leases, Fencing tokens");
  assert.equal(plannedLine([]), "");
});
