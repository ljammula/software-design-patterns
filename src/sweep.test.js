import test from "node:test";
import assert from "node:assert/strict";
import {
  cellKey, stale, neverStale, cellWord, oftenUnavailable, overlapGuaranteed, cellFacts, grid, score, scoreLine, verdictText, surprises,
} from "./sweep.js";

// The quorum rows (N=3, 30 fault cases) as recorded.
const rows = [
  [1, 1, 15, 30], [1, 2, 30, 30], [1, 3, 30, 8], [2, 1, 15, 30], [2, 2, 30, 30], [2, 3, 30, 8], [3, 1, 30, 6], [3, 2, 30, 6], [3, 3, 30, 1],
].map(([w, r, correct, completed]) => ({ values: [w, r], cases: 30, correct, completed }));
const sweep = { total: 3, params: [{ name: "W", values: [1, 2, 3] }, { name: "R", values: [1, 2, 3] }], rows };
const row = (w, r) => rows.find((x) => x.values[0] === w && x.values[1] === r);

test("a cell is never stale or sometimes stale, from the stale count", () => {
  assert.equal(stale(row(1, 1)), 15);
  assert.equal(cellWord(row(1, 1)), "sometimes stale");
  assert.equal(cellWord(row(3, 3)), "never stale");
  assert.equal(neverStale({ cases: 0, correct: 0 }), true);
});

test("often unavailable when fewer than half the cases finished", () => {
  assert.equal(oftenUnavailable(row(3, 3)), true);
  assert.equal(oftenUnavailable(row(1, 3)), true);
  assert.equal(oftenUnavailable(row(2, 2)), false);
  assert.equal(oftenUnavailable({ cases: 30, completed: 15 }), false);
  assert.equal(oftenUnavailable({ cases: 30, completed: 14 }), true);
});

test("overlap is guaranteed only when the counts sum above the total", () => {
  assert.equal(overlapGuaranteed([1, 2], 3), false);
  assert.equal(overlapGuaranteed([2, 2], 3), true);
  assert.equal(cellKey([2, 3]), "2,3");
});

test("each cell shows stale reads, finished, and the overlap badge", () => {
  assert.deepEqual(cellFacts(row(1, 2), 3), ["stale reads: 0", "finished: 30 of 30", "overlap: no guarantee"]);
  assert.deepEqual(cellFacts(row(3, 2), 3), ["stale reads: 0", "finished: 6 of 30", "overlap: guaranteed", "often unavailable"]);
  assert.deepEqual(cellFacts(row(1, 1), 3), ["stale reads: 15", "finished: 30 of 30", "overlap: no guarantee"]);
  assert.deepEqual(cellFacts(row(1, 1)), ["stale reads: 15", "finished: 30 of 30"]);
});

test("the grid has the first parameter down and the second across", () => {
  const g = grid(sweep);
  assert.equal(g.down, "W");
  assert.deepEqual(g.acrossValues, [1, 2, 3]);
  assert.equal(g.cells[1][2].completed, 8);
});

test("no grid unless there are two parameters and a row for every pair", () => {
  assert.equal(grid(null), null);
  assert.equal(grid({ params: [{ name: "W", values: [1, 2] }], rows: [] }), null);
  assert.equal(grid({ ...sweep, rows: rows.slice(1) }), null);
});

test("marking every never-stale cell scores 9 of 9", () => {
  const marked = rows.filter(neverStale).map((r) => cellKey(r.values));
  assert.equal(marked.length, 7);
  assert.equal(scoreLine(score(sweep, marked)), "You marked 9 of 9 right.");
});

test("marking only W=2, R=2 scores 3 of 9", () => {
  const result = score(sweep, ["2,2"]);
  assert.equal(result.right, 3); // that cell, plus the two stale cells left unmarked
  assert.equal(result.total, 9);
});

test("marking a stale cell is not right, and marks on missing cells are ignored", () => {
  const result = score(sweep, ["1,1", "9,9"]);
  assert.equal(result.cells.find((c) => c.key === "1,1").right, false);
  assert.equal(result.cells.length, 9);
});

test("scoring does not change its inputs", () => {
  const before = JSON.stringify(sweep);
  const marks = ["1,2"];
  score(sweep, marks);
  assert.equal(JSON.stringify(sweep), before);
  assert.deepEqual(marks, ["1,2"]);
});

test("verdict text is one of four fixed phrases", () => {
  assert.equal(verdictText({ marked: true, right: true }), "You marked it: right");
  assert.equal(verdictText({ marked: true, right: false }), "You marked it: not this time");
  assert.equal(verdictText({ marked: false, right: true }), "You left it unmarked: right");
  assert.equal(verdictText({ marked: false, right: false }), "You left it unmarked: not this time");
});

test("the surprises name the clean no-guarantee cell and the guaranteed but unavailable cells", () => {
  const text = surprises(sweep);
  assert.match(text, /no overlap guarantee can still look clean in a sample.*\(W=1, R=2 here\)/);
  assert.match(text, /guaranteed setting can be often unavailable.*W=1, R=3; W=2, R=3; W=3, R=1; W=3, R=2; W=3, R=3 here/);
  assert.equal(surprises({ ...sweep, total: 0 }), "");
  assert.equal(surprises({ ...sweep, rows: rows.map((r) => ({ ...r, correct: 0, completed: 30 })) }), "");
});
