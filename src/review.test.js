import { test } from "node:test";
import assert from "node:assert/strict";
import {
  INTERVALS, NEW_PER_DAY, epochDay, cardKey, emptyState, review, dueQueue, stats, parseState, serializeState,
} from "./review.js";

const mk = (id, text = "q " + id, opts = ["a", "b"]) => ({
  id, question: text, options: opts.map((t, i) => ({ text: t, correct: i === 0 })),
});
const deck = (n) => Array.from({ length: n }, (_, i) => mk("c" + i));

test("epochDay: UTC boundary with positive and negative offsets", () => {
  const DAY = 86400000;
  // ms 0 is 1970-01-01T00:00Z = day 0 in UTC.
  assert.equal(epochDay(0, 0), 0);
  // tz 300 (UTC-5): local time is 1969-12-31 19:00 = day -1.
  assert.equal(epochDay(0, 300), -1);
  // tz -600 (UTC+10): local time is 1970-01-01 10:00 = day 0.
  assert.equal(epochDay(0, -600), 0);
  // 1970-01-02T00:00Z (ms = DAY): UTC day 1; UTC-5 is still day 0 (19:00); UTC+10 is day 1 (10:00).
  assert.equal(epochDay(DAY, 0), 1);
  assert.equal(epochDay(DAY, 300), 0);
  assert.equal(epochDay(DAY, -600), 1);
  // One ms before UTC midnight: day 0 in UTC, day 1 in UTC+14 (tz -840, 13:59 local).
  assert.equal(epochDay(DAY - 1, 0), 0);
  assert.equal(epochDay(DAY - 1, -840), 1);
});

test("promotion ladder: a new card answered right goes to box 2; five right answers reach box 5", () => {
  let s = emptyState();
  const key = "k";
  const boxes = [2, 3, 4, 5, 5];
  let today = 100;
  boxes.forEach((box, i) => {
    s = review(s, key, true, today);
    assert.equal(s.cards[key].box, box);
    assert.equal(s.cards[key].due, today + INTERVALS[box - 1]);
    assert.equal(s.cards[key].seen, i + 1);
    assert.equal(s.cards[key].right, i + 1);
    assert.equal(s.cards[key].last, today);
    assert.equal(s.cards[key].introduced, 100);
    today = s.cards[key].due;
  });
});

test("a wrong answer from box 4 goes to box 1, due tomorrow", () => {
  let s = emptyState();
  for (let i = 0; i < 3; i++) s = review(s, "k", true, 10 + i); // boxes 2, 3, 4
  assert.equal(s.cards.k.box, 4);
  s = review(s, "k", false, 50);
  assert.equal(s.cards.k.box, 1);
  assert.equal(s.cards.k.due, 51);
  assert.equal(s.cards.k.right, 3);
  assert.equal(s.cards.k.seen, 4);
});

test("review does not mutate its input", () => {
  const s = review(emptyState(), "k", true, 5);
  const before = JSON.stringify(s);
  const next = review(s, "k", true, 6);
  assert.equal(JSON.stringify(s), before);
  assert.notEqual(next, s);
  assert.notEqual(next.cards, s.cards);
});

test("dueQueue: overdue before due-today, lower box first on ties, then new cards", () => {
  const d = deck(6);
  const card = (box, due) => ({ box, due, seen: 1, right: 1, last: 0, introduced: 0 });
  const state = {
    v: 1,
    cards: {
      [cardKey(d[0])]: card(3, 20), // due today, box 3
      [cardKey(d[1])]: card(1, 20), // due today, box 1
      [cardKey(d[2])]: card(5, 18), // overdue
      [cardKey(d[3])]: card(2, 21), // not due
    },
  };
  const ids = dueQueue(state, d, 20).map((q) => q.id);
  assert.deepEqual(ids, ["c2", "c1", "c0", "c4", "c5"]);
});

test("dueQueue caps new cards at 10 and counts those introduced today", () => {
  const d = deck(30);
  assert.equal(dueQueue(emptyState(), d, 5).length, NEW_PER_DAY);
  let s = emptyState();
  for (let i = 0; i < 4; i++) s = review(s, cardKey(d[i]), true, 5);
  const q = dueQueue(s, d, 5);
  assert.equal(q.length, 6);
  assert.deepEqual(q.map((x) => x.id), ["c4", "c5", "c6", "c7", "c8", "c9"]);
  assert.equal(dueQueue(s, d, 5, 3).length, 0);
});

test("an edited question gets a new key and its old card is ignored", () => {
  const a = mk("x", "q", ["one", "two"]);
  const b = mk("x", "q", ["one", "changed"]);
  assert.notEqual(cardKey(a), cardKey(b));
  assert.equal(cardKey(a), cardKey(mk("x", "q", ["one", "two"])));
  const s = review(emptyState(), cardKey(a), true, 1);
  assert.equal(dueQueue(s, [b], 5).length, 1);
  const st = stats(s, [b], 5);
  assert.equal(st.unseen, 1);
  assert.deepEqual(st.boxes, [0, 0, 0, 0, 0]);
  assert.equal(st.nextDue, null);
});

test("stats: counts, mastered and nextDue", () => {
  const d = deck(5);
  let s = emptyState();
  for (let i = 0; i < 5; i++) s = review(s, cardKey(d[0]), true, i * 20); // box 5 at day 80, due 96
  s = review(s, cardKey(d[1]), true, 90); // box 2, due 92
  s = review(s, cardKey(d[2]), true, 85); // box 2, due 87
  const st = stats(s, d, 90);
  assert.equal(st.due, 1);
  assert.equal(st.mastered, 1);
  assert.deepEqual(st.boxes, [0, 2, 0, 0, 1]);
  assert.equal(st.unseen, 2);
  assert.equal(st.nextDue, 92);
  assert.equal(st.newToday, 2);
  assert.equal(stats(emptyState(), d, 1).nextDue, null);
});

test("parseState rejects bad input and accepts a round trip", () => {
  const good = { box: 2, due: 5, seen: 2, right: 1, last: 3, introduced: 1 };
  const text = (over, v = 1) => JSON.stringify({ v, cards: { k: { ...good, ...over } } });
  assert.throws(() => parseState(text({}, 2)), /version/);
  assert.throws(() => parseState(text({ box: 0 })), /box/);
  assert.throws(() => parseState(text({ box: 6 })), /box/);
  assert.throws(() => parseState(text({ right: 3 })), /right/);
  assert.throws(() => parseState(text({ due: 1.5 })), /due/);
  assert.throws(() => parseState("nope"), /not JSON/);
  assert.throws(() => parseState('{"v":1,"cards":[]}'), /object/);
  let s = review(emptyState(), "b", true, 4);
  s = review(s, "a", false, 4);
  assert.deepEqual(parseState(serializeState(s)), s);
  assert.equal(serializeState(parseState(serializeState(s))), serializeState(s));
});

test("a new card answered wrong stays in box 1, due tomorrow", () => {
  const s = review(emptyState(), "k", false, 50);
  assert.deepEqual(s.cards.k, { box: 1, due: 51, seen: 1, right: 0, last: 50, introduced: 50 });
});
