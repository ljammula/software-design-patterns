import { test } from "node:test";
import assert from "node:assert/strict";
import {
  emptyLearn, markSeen, isSeen, recordPredict, markStep, stepsDone, applyAnswer, stripLevel, stripFill, answerCount,
  parseLearn, serializeLearn, serializeProgress, parseProgress, readyLine, parseReviewSafe,
  levelOf, setLevel, layerState, reviewDeck, DEFAULT_LEVEL, chooseLevel, pickStretch, calibration, calibrationLine, calibrationLinks,
} from "./learn.js";
import { review, emptyState, parseState, serializeState } from "./review.js";

const TODAY = 100;
const answered = { choice: 1, correct: true, sure: false, day: 99 };

test("a prediction is recorded without mutating the input", () => {
  const before = emptyLearn();
  const after = recordPredict(before, "quorum", answered);
  assert.deepEqual(before, emptyLearn());
  assert.deepEqual(after.predict.quorum, answered);
});

test("steps are kept unique and sorted", () => {
  let l = emptyLearn();
  for (const s of [3, 1, 3, 2]) l = markStep(l, "p", s);
  assert.deepEqual(stepsDone(l, "p"), [1, 2, 3]);
  assert.deepEqual(stepsDone(l, "other"), []);
});

function box(state, key) {
  return state.cards[key].box;
}

test("right and sure advances one box", () => {
  const start = review(emptyState(), "k", true, TODAY);
  const out = applyAnswer(start, "k", true, true, TODAY, review);
  assert.equal(out.action, "advance");
  assert.equal(out.requeue, false);
  assert.equal(box(out.state, "k"), 3);
});

test("right and guessing holds the box and makes the card due tomorrow", () => {
  const start = review(emptyState(), "k", true, TODAY);
  const out = applyAnswer(start, "k", true, false, TODAY + 2, review);
  assert.equal(out.action, "hold");
  assert.equal(out.requeue, false);
  assert.equal(box(out.state, "k"), 2);
  assert.equal(out.state.cards.k.due, TODAY + 3);
  assert.equal(out.state.cards.k.seen, 2);
  assert.equal(out.state.cards.k.right, 2);
});

test("right and guessing on a new card starts it in box 1", () => {
  const out = applyAnswer(emptyState(), "k", true, false, TODAY, review);
  assert.equal(box(out.state, "k"), 1);
  assert.equal(out.state.cards.k.introduced, TODAY);
});

test("wrong and guessing resets to box 1 without a requeue", () => {
  const start = review(review(emptyState(), "k", true, TODAY), "k", true, TODAY);
  const out = applyAnswer(start, "k", false, false, TODAY, review);
  assert.equal(out.action, "reset");
  assert.equal(out.requeue, false);
  assert.equal(box(out.state, "k"), 1);
});

test("wrong and sure resets to box 1 and asks for a requeue", () => {
  const start = review(emptyState(), "k", true, TODAY);
  const out = applyAnswer(start, "k", false, true, TODAY, review);
  assert.equal(out.action, "requeue");
  assert.equal(out.requeue, true);
  assert.equal(box(out.state, "k"), 1);
});

test("applyAnswer never mutates its input", () => {
  const start = review(emptyState(), "k", true, TODAY);
  const frozen = JSON.stringify(start);
  for (const [correct, sure] of [[true, true], [true, false], [false, true], [false, false]]) {
    applyAnswer(start, "k", correct, sure, TODAY, review);
  }
  assert.equal(JSON.stringify(start), frozen);
});

test("strip level is the lowest box, and 0 while any card is unseen", () => {
  let s = review(emptyState(), "a", true, TODAY);
  s = review(review(s, "b", true, TODAY), "b", true, TODAY);
  assert.equal(stripLevel(s, ["a", "b"]), 2);
  assert.equal(stripLevel(s, ["a", "b", "c"]), 0);
  assert.equal(stripLevel(s, []), 0);
});

test("strip fill scales the level to the number of lanes", () => {
  assert.equal(stripFill(0, 5), 0);
  assert.equal(stripFill(1, 5), 1);
  assert.equal(stripFill(5, 5), 5);
  assert.equal(stripFill(1, 2), 1);
  assert.equal(stripFill(5, 2), 2);
});

test("answer count adds card answers and predictions", () => {
  let s = review(review(emptyState(), "a", true, TODAY), "a", false, TODAY);
  s = review(s, "b", true, TODAY);
  assert.equal(answerCount(s, recordPredict(emptyLearn(), "p", answered)), 4);
});

function sample() {
  let l = recordPredict(emptyLearn(), "quorum", answered);
  l = markStep(l, "quorum", 2);
  return { r: review(emptyState(), "quorum:0@ab", true, TODAY), l };
}

test("learn state round trips and keys are sorted", () => {
  const { l } = sample();
  const text = serializeLearn(l);
  assert.deepEqual(JSON.parse(JSON.stringify(parseLearn(text))), l);
  assert.equal(serializeLearn(parseLearn(text)), text);
  const two = recordPredict(recordPredict(emptyLearn(), "zeta", answered), "alpha", answered);
  assert.deepEqual(Object.keys(parseLearn(serializeLearn(two)).predict), ["alpha", "zeta"]);
});

test("progress file round trips and is byte stable", () => {
  const { r, l } = sample();
  const text = serializeProgress(r, l, serializeState);
  const back = parseProgress(text, parseState);
  assert.deepEqual(JSON.parse(JSON.stringify(back.learn)), JSON.parse(JSON.stringify(l)));
  assert.deepEqual(back.review, r);
  assert.equal(serializeProgress(back.review, back.learn, serializeState), text);
  assert.deepEqual(Object.keys(JSON.parse(text)), ["learn", "review", "v"]);
});

const bad = (mutate, pattern) => {
  const { r, l } = sample();
  const data = JSON.parse(serializeProgress(r, l, serializeState));
  mutate(data);
  assert.throws(() => parseProgress(JSON.stringify(data), parseState), pattern);
};

test("each invalid field is rejected with its name", () => {
  assert.throws(() => parseProgress("{", parseState), /not JSON/);
  bad((d) => { d.v = 2; }, /\bv is not 1/);
  bad((d) => { delete d.learn; }, /learn is missing/);
  bad((d) => { delete d.review; }, /review is missing/);
  bad((d) => { d.learn.predict.quorum.choice = 7; }, /learn\.predict\.quorum\.choice/);
  bad((d) => { d.learn.predict.quorum.correct = "yes"; }, /learn\.predict\.quorum\.correct/);
  bad((d) => { d.learn.predict.quorum.sure = 1; }, /learn\.predict\.quorum\.sure/);
  bad((d) => { d.learn.predict.quorum.day = 1.5; }, /learn\.predict\.quorum\.day/);
  bad((d) => { d.learn.steps.quorum = [9]; }, /learn\.steps\.quorum/);
  bad((d) => { d.learn.predict = []; }, /learn\.predict is not an object/);
  bad((d) => { d.review.cards["quorum:0@ab"].box = 9; }, /quorum:0@ab/);
});

test("a bad file returns nothing, so nothing can be replaced", () => {
  let replaced = false;
  const importFile = (text) => {
    const parsed = parseProgress(text, parseState);
    replaced = true;
    return parsed;
  };
  assert.throws(() => importFile('{"v":1,"review":{"v":1,"cards":{}},"learn":{"v":1,"predict":{"p":{}},"steps":{}}}'));
  assert.equal(replaced, false);
});

test("ready line: one wording, zero parts left out", () => {
  assert.equal(readyLine(3, 4), "7 cards ready: 3 due, 4 new");
  assert.equal(readyLine(0, 4), "4 cards ready: 4 new");
  assert.equal(readyLine(2, 0), "2 cards ready: 2 due");
  assert.equal(readyLine(1, 0), "1 card ready: 1 due");
  assert.equal(readyLine(0, 0), "No cards ready.");
});

test("the learn state has no sure map, and a file that still has one parses with it ignored", () => {
  assert.deepEqual(Object.keys(emptyLearn()).sort(), ["level", "predict", "seen", "steps", "v"]);
  const { r, l } = sample();
  const data = JSON.parse(serializeProgress(r, l, serializeState));
  assert.equal("sure" in data.learn, false);
  data.learn.sure = { "quorum:0@ab": true, "bad": "not even a boolean" };
  const back = parseProgress(JSON.stringify(data), parseState);
  assert.equal("sure" in back.learn, false);
  assert.equal(parseLearn(JSON.stringify({ v: 1, predict: {}, steps: {}, sure: { a: 1 } })).sure, undefined);
});

test("keys that could reach an object's prototype are rejected, naming the key", () => {
  for (const key of ["__proto__", "constructor", "prototype"]) {
    const learnFile = (field) => `{"v":1,"review":{"v":1,"cards":{}},"learn":{"v":1,"predict":{},"steps":{},"${field}":{}}}`;
    const inPredict = '{"v":1,"review":{"v":1,"cards":{}},"learn":{"v":1,"predict":{"' + key + '":{"choice":0,"correct":true,"sure":true,"day":1}},"steps":{}}}';
    const inSteps = '{"v":1,"review":{"v":1,"cards":{}},"learn":{"v":1,"predict":{},"steps":{"' + key + '":[1]}}}';
    const inCards = '{"v":1,"review":{"v":1,"cards":{"' + key + '":{"box":1,"due":1,"seen":1,"right":1,"last":1,"introduced":1}}},"learn":{"v":1,"predict":{},"steps":{}}}';
    for (const text of [inPredict, inSteps, inCards]) {
      assert.throws(() => parseProgress(text, parseState), (e) => e.message.includes(key) && /key/.test(e.message));
    }
    assert.ok(learnFile("x"));
  }
});

test("a parsed map has no prototype to poison", () => {
  const parsed = parseLearn('{"v":1,"predict":{},"steps":{}}');
  assert.equal(Object.getPrototypeOf(parsed.predict), null);
  assert.equal(parsed.predict.constructor, undefined);
});

test("a stored review value with a forbidden key is rejected before it is parsed", () => {
  assert.throws(() => parseReviewSafe('{"v":1,"cards":{"__proto__":{"box":1}}}', parseState), /__proto__/);
  assert.deepEqual(parseReviewSafe(serializeState(emptyState()), parseState), emptyState());
});

test("the level defaults to Standard, is set without mutating, and ignores a bad value", () => {
  const before = emptyLearn();
  assert.equal(levelOf(before), DEFAULT_LEVEL);
  const deep = setLevel(before, 3);
  assert.equal(levelOf(deep), 3);
  assert.equal(levelOf(before), 2);
  for (const bad of [0, 4, 1.5, "2", null, undefined]) assert.equal(setLevel(deep, bad), deep);
  assert.equal(levelOf({ v: 1, predict: {}, steps: {} }), 2);
});

test("the level is saved, and a file without one reads as Standard", () => {
  const saved = parseLearn(serializeLearn(setLevel(emptyLearn(), 1)));
  assert.equal(saved.level, 1);
  assert.equal(parseLearn('{"v":1,"predict":{},"steps":{}}').level, 2);
  for (const bad of ["7", '"2"', "2.5", "null", "true"]) {
    assert.equal(parseLearn('{"v":1,"predict":{},"steps":{},"level":' + bad + "}").level, 2, bad);
  }
  assert.throws(() => parseLearn('{"v":1,"predict":[],"steps":{},"level":7}'), /learn\.predict/);
  assert.equal(levelOf(recordPredict(setLevel(emptyLearn(), 3), "q", answered)), 3);
});

test("each level opens its own layers: Basics the Basics block, Deep the Deep dive, Standard neither", () => {
  assert.deepEqual(layerState(1), { basics: true, glosses: true, deep: false, compare: false });
  assert.deepEqual(layerState(2), { basics: false, glosses: false, deep: false, compare: true });
  assert.deepEqual(layerState(3), { basics: false, glosses: false, deep: true, compare: true });
});

const cardKey = (q) => q.id;
const seen = (last) => ({ box: 1, due: 0, seen: 1, right: 1, last, introduced: last });

test("the review deck holds cards at or below the level plus one stretch card above", () => {
  const deck = [{ id: "a", level: 2 }, { id: "b", level: 1 }, { id: "c", level: 3 }, { id: "d", level: 2 }, { id: "e" }];
  const ids = (level) => reviewDeck(deck, level, {}, cardKey).map((q) => q.id);
  assert.deepEqual(ids(1), ["a", "b"]);
  assert.deepEqual(ids(2), ["a", "b", "c", "d", "e"]);
  assert.deepEqual(ids(3), ["a", "b", "c", "d", "e"]);
  assert.deepEqual(reviewDeck([], 2, {}, cardKey), []);
});

test("the stretch card is the first unseen card a level up; seen cards stay in the deck", () => {
  const deck = [{ id: "a", level: 1 }, { id: "x", level: 2 }, { id: "y", level: 2 }, { id: "z", level: 3 }];
  const ids = (cards, fixed) => reviewDeck(deck, 1, cards, cardKey, fixed).map((q) => q.id);
  assert.equal(pickStretch(deck, 1, {}, cardKey), "x");
  assert.equal(pickStretch(deck, 1, { x: seen(5) }, cardKey), "y");
  assert.equal(pickStretch(deck, 1, { x: seen(5), y: seen(5) }, cardKey), null);
  assert.deepEqual(ids({}), ["a", "x"]);
  assert.deepEqual(ids({ x: seen(5) }), ["a", "x", "y"]);
});

test("a session's stretch card is fixed: answering it mid-session does not change the deck", () => {
  const deck = [{ id: "a", level: 1 }, { id: "x", level: 2 }, { id: "y", level: 2 }];
  const fixed = pickStretch(deck, 1, {}, cardKey);
  const before = reviewDeck(deck, 1, {}, cardKey, fixed).map((q) => q.id);
  const after = reviewDeck(deck, 1, { x: seen(5) }, cardKey, fixed).map((q) => q.id);
  assert.deepEqual(before, ["a", "x"]);
  assert.deepEqual(after, before);
  assert.deepEqual(reviewDeck(deck, 1, {}, cardKey, null).map((q) => q.id), ["a"]);
});

test("a stretch card answered in one session is still in the deck, and due, later", () => {
  const deck = [{ id: "a", level: 1 }, { id: "x", level: 2 }, { id: "y", level: 2 }];
  const cards = { x: { ...seen(10), due: 12 } };
  const later = reviewDeck(deck, 1, cards, cardKey, pickStretch(deck, 1, cards, cardKey));
  assert.deepEqual(later.map((q) => q.id), ["a", "x", "y"]);
  assert.equal(cards[cardKey(later[1])].due, 12);
});

test("choosing a level before any answer is kept in memory and not saved", () => {
  const first = chooseLevel(emptyLearn(), 1, false);
  assert.equal(levelOf(first.learn), 1);
  assert.equal(first.save, false);
  const later = chooseLevel(emptyLearn(), 3, true);
  assert.equal(levelOf(later.learn), 3);
  assert.equal(later.save, true);
  assert.equal(chooseLevel(emptyLearn(), 9, true).save, false);
  const answeredFirst = recordPredict(first.learn, "q", answered);
  assert.equal(levelOf(answeredFirst), 1);
});

test("the step player's seen flag is kept per unit, round-trips, and is absent in older files", () => {
  const before = emptyLearn();
  const once = markSeen(before, "quorum");
  assert.deepEqual(before, emptyLearn());
  assert.equal(isSeen(once, "quorum"), true);
  assert.equal(isSeen(once, "other"), false);
  assert.equal(isSeen({ v: 1, predict: {}, steps: {} }, "quorum"), false);
  assert.equal(isSeen(parseLearn(serializeLearn(once)), "quorum"), true);
  assert.deepEqual(Object.keys(parseLearn(JSON.stringify({ v: 1, predict: {}, steps: {} })).seen), []);
  assert.throws(() => parseLearn(JSON.stringify({ v: 1, predict: {}, steps: {}, seen: { q: 1 } })), /learn\.seen\.q/);
});

test("calibration counts sure and right, sure and wrong, and guessing", () => {
  const cal = calibration([
    { id: "a:0", correct: true, sure: true },
    { id: "a:1", correct: false, sure: true },
    { id: "b:0", correct: true, sure: false },
    { id: "b:1", correct: false, sure: false },
    { id: "c:0", correct: true, sure: true },
  ]);
  assert.deepEqual(cal, { sureRight: 2, sureWrong: 1, guessing: 2, wrong: ["a:1"] });
});

test("calibration lists a sure-and-wrong card once even when it was asked again", () => {
  const cal = calibration([
    { id: "a:1", correct: false, sure: true },
    { id: "a:1", correct: false, sure: true },
    { id: "z:0", correct: false, sure: true },
  ]);
  assert.equal(cal.sureWrong, 3);
  assert.deepEqual(cal.wrong, ["a:1", "z:0"]);
});

test("calibration of no answers is zeros and does not mutate its input", () => {
  assert.deepEqual(calibration([]), { sureRight: 0, sureWrong: 0, guessing: 0, wrong: [] });
  const input = [{ id: "a", correct: false, sure: true }];
  const copy = JSON.parse(JSON.stringify(input));
  calibration(input);
  assert.deepEqual(input, copy);
});

test("calibration line is the one wording", () => {
  assert.equal(
    calibrationLine({ sureRight: 6, sureWrong: 1, guessing: 3, wrong: [] }),
    "Sure and right 6, sure and wrong 1, guessing 3",
  );
});

test("calibration links point at the unit's Practise step or the note, and skip cards with no home", () => {
  const deck = [
    { id: "quorum:2", unit: "quorum" },
    { id: "note:n1:0", unit: null, note: "n1" },
    { id: "scenario:s", unit: null },
  ];
  const links = calibrationLinks(["note:n1:0", "quorum:2", "scenario:s", "gone:1"], deck, { quorum: "Quorum" }, { n1: "A note" });
  assert.deepEqual(links, [
    { href: "#n-n1", text: "A note" },
    { href: "#u-quorum-s5", text: "Quorum, question 3" },
  ]);
});
