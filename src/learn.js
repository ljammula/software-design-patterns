// Pure learning-progress logic: prediction answers, steps done, the progress file, and the
// progress marks. No DOM, no clock, no storage. Works as an ES module under node; build.py turns it into a
// classic script (window.Learn) for file:// pages. The review module's functions are passed in, so this file
// imports nothing and the classic-script conversion stays a plain wrap.

export const STEPS = 6;
export const DEFAULT_LEVEL = 2;
const MAX_LEVEL = 3;
const MAX_BOX = 5;

export function emptyLearn() {
  return { v: 1, predict: {}, steps: {}, seen: {}, level: DEFAULT_LEVEL };
}

function isLevel(n) {
  return Number.isInteger(n) && n >= 1 && n <= MAX_LEVEL;
}

// The reader's level: 1 Basics, 2 Standard, 3 Deep. A missing or bad value reads as the default.
export function levelOf(learn) {
  return isLevel(learn.level) ? learn.level : DEFAULT_LEVEL;
}

// Returns a new state with the level set; a value that is not 1, 2 or 3 leaves it as it was.
export function setLevel(learn, level) {
  return isLevel(level) ? { ...learn, level } : learn;
}

// Which foldable layers are open at a level: Basics opens the Basics block and the line-by-line glosses, Deep opens
// the Deep dive and the comparison's method notes, Standard folds both and opens the full comparison table (Basics
// folds it and shows the short one). Folding never removes anything: every layer stays in the page.
export function layerState(level) {
  return { basics: level === 1, glosses: level === 1, deep: level === MAX_LEVEL, compare: level !== 1 };
}

function cardLevelOf(q) {
  return isLevel(q.level) ? q.level : DEFAULT_LEVEL;
}

// The key of the stretch card: the first card one level above that the reader has not seen yet, or null. `cards` is
// the review state's card map and `keyOf` its card key. A review session picks it once and keeps it (see reviewDeck).
export function pickStretch(deck, level, cards, keyOf) {
  const unseen = deck.find((q) => cardLevelOf(q) === level + 1 && !cards[keyOf(q)]);
  return unseen ? keyOf(unseen) : null;
}

// The cards a review draws from at a level: every card at or below it, every card the reader has already seen (it is
// scheduled, so it stays due), and the stretch card. Pass the session's stretch key (a key, or null for none) to keep
// the deck the same size while the session runs; leave it out to pick one now.
export function reviewDeck(deck, level, cards, keyOf, stretchKey) {
  const stretch = stretchKey === undefined ? pickStretch(deck, level, cards, keyOf) : stretchKey;
  return deck.filter((q) => cardLevelOf(q) <= level || cards[keyOf(q)] || keyOf(q) === stretch);
}

// A level choice. The level is saved together with the first answer, not before: until the reader answers something
// nothing is stored in the browser (the "stored only after the first answer" promise), so a level picked before any
// answer lasts for the visit and is lost on reload. Returns {learn, save}; `save` says whether to write storage now.
export function chooseLevel(learn, level, hadStored) {
  return { learn: setLevel(learn, level), save: hadStored && isLevel(level) };
}

// {choice, correct, sure, day}; returns a new state.
export function recordPredict(learn, id, answer) {
  return { ...learn, predict: { ...learn.predict, [id]: { ...answer } } };
}

export function markStep(learn, id, step) {
  const done = new Set(learn.steps[id] || []);
  done.add(step);
  return { ...learn, steps: { ...learn.steps, [id]: [...done].sort((a, b) => a - b) } };
}

// The step player of a unit has been used in an earlier visit (or this one): the next visit fades its sentences.
export function markSeen(learn, id) {
  return { ...learn, seen: { ...(learn.seen || {}), [id]: true } };
}

export function isSeen(learn, id) {
  return Boolean(learn.seen && learn.seen[id] === true);
}

export function stepsDone(learn, id) {
  return (learn.steps[id] || []).slice();
}

// The one wording for counts of cards: "<n> cards ready: <due> due, <new> new", zero parts left out.
export function readyLine(due, fresh) {
  const total = due + fresh;
  if (total === 0) return "No cards ready.";
  const parts = [];
  if (due > 0) parts.push(due + " due");
  if (fresh > 0) parts.push(fresh + " new");
  return total + (total === 1 ? " card" : " cards") + " ready: " + parts.join(", ");
}

// What one answer does to the review state. The four cases:
//   right and sure    -> advance (one box up)
//   right and guessing -> hold (same box, due tomorrow; a new card starts in box 1)
//   wrong and guessing -> reset (box 1)
//   wrong and sure     -> reset, and the card returns at the end of this session (requeue)
// `reviewFn` is review.review. Returns {state, action, requeue}; the input is never mutated.
export function applyAnswer(reviewState, key, correct, sure, today, reviewFn) {
  if (correct && sure) return { state: reviewFn(reviewState, key, true, today), action: "advance", requeue: false };
  if (!correct) {
    const action = sure ? "requeue" : "reset";
    return { state: reviewFn(reviewState, key, false, today), action, requeue: sure };
  }
  return { state: hold(reviewState, key, today), action: "hold", requeue: false };
}

// The closing calibration of a review session. `results` is [{id, correct, sure}]. Counts how often the reader was
// sure and right, sure and wrong, and guessing (right or wrong), and lists the cards answered sure and wrong, once
// each, in the order answered, so the page can link them. Never mutates its input.
export function calibration(results) {
  const out = { sureRight: 0, sureWrong: 0, guessing: 0, wrong: [] };
  for (const r of results) {
    if (!r.sure) out.guessing += 1;
    else if (r.correct) out.sureRight += 1;
    else {
      out.sureWrong += 1;
      if (!out.wrong.includes(r.id)) out.wrong.push(r.id);
    }
  }
  return out;
}

// Where each sure-and-wrong card lives: [{href, text}] in the order given. A unit's card links to that unit's Practise
// step ("<title>, question <n>"), a note's card to the note; a card with no home on the page is left out.
// `deck` is the review deck, `unitTitles` and `noteTitles` map ids to titles.
export function calibrationLinks(wrongIds, deck, unitTitles, noteTitles) {
  const links = [];
  for (const id of wrongIds) {
    const card = deck.find((q) => q.id === id);
    if (card && card.unit && unitTitles[card.unit]) {
      const n = Number(id.split(":").pop()) + 1;
      links.push({ href: "#u-" + card.unit + "-s5", text: unitTitles[card.unit] + ", question " + n });
    } else if (card && card.note && noteTitles[card.note]) {
      links.push({ href: "#n-" + card.note, text: noteTitles[card.note] });
    }
  }
  return links;
}

// The one line: "Sure and right 6, sure and wrong 1, guessing 3".
export function calibrationLine(cal) {
  return "Sure and right " + cal.sureRight + ", sure and wrong " + cal.sureWrong + ", guessing " + cal.guessing;
}

function hold(reviewState, key, today) {
  const old = reviewState.cards[key];
  const card = {
    box: old ? old.box : 1,
    due: today + 1,
    seen: (old ? old.seen : 0) + 1,
    right: (old ? old.right : 0) + 1,
    last: today,
    introduced: old ? old.introduced : today,
  };
  return { v: 1, cards: { ...reviewState.cards, [key]: card } };
}

// The lowest Leitner box among a pattern's cards (0 when any card is unseen or there are none).
export function stripLevel(reviewState, keys) {
  if (keys.length === 0) return 0;
  let lowest = MAX_BOX;
  for (const key of keys) {
    const card = reviewState.cards[key];
    if (!card) return 0;
    lowest = Math.min(lowest, card.box);
  }
  return lowest;
}

// How many of a pattern's lane cells to fill for a level 0-5.
export function stripFill(level, lanes) {
  return Math.ceil((level * lanes) / MAX_BOX);
}

// Answers stored in this browser: card answers plus predictions.
export function answerCount(reviewState, learn) {
  const cards = Object.values(reviewState.cards).reduce((n, c) => n + c.seen, 0);
  return cards + Object.keys(learn.predict).length;
}

function isInt(n) {
  return Number.isInteger(n);
}

function isMap(v) {
  return v !== null && typeof v === "object" && !Array.isArray(v);
}

function fail(field, what) {
  return new Error("Invalid progress file: " + field + " " + what);
}

function checkPredict(id, p) {
  const at = "learn.predict." + id;
  if (!isMap(p)) throw fail(at, "is not an object");
  if (!isInt(p.choice) || p.choice < 0 || p.choice > 2) throw fail(at + ".choice", "is not 0, 1 or 2");
  if (typeof p.correct !== "boolean") throw fail(at + ".correct", "is not true or false");
  if (typeof p.sure !== "boolean") throw fail(at + ".sure", "is not true or false");
  if (!isInt(p.day)) throw fail(at + ".day", "is not an integer");
  return { choice: p.choice, correct: p.correct, day: p.day, sure: p.sure };
}

function checkSeen(id, flag) {
  if (flag !== true) throw fail("learn.seen." + id, "is not true");
  return true;
}

function checkSteps(id, list) {
  const at = "learn.steps." + id;
  if (!Array.isArray(list) || !list.every((n) => isInt(n) && n >= 1 && n <= STEPS)) {
    throw fail(at, "is not a list of steps 1-" + STEPS);
  }
  return [...new Set(list)].sort((a, b) => a - b);
}

const FORBIDDEN_KEYS = ["__proto__", "constructor", "prototype"];

// Throws, naming the key, when an object read from a file or from storage holds a key that could reach a prototype.
function assertSafeKeys(value, field) {
  for (const key of Object.keys(value)) {
    if (FORBIDDEN_KEYS.includes(key)) throw fail(field, "has the key " + key + ", which is not allowed");
  }
}

// A map with no prototype, filled in sorted key order.
function mapOf(value, field, check) {
  if (!isMap(value)) throw fail(field, "is not an object");
  assertSafeKeys(value, field);
  const out = Object.create(null);
  for (const key of Object.keys(value).sort()) out[key] = check(key, value[key]);
  return out;
}

// review.parseState for a stored value or an imported one: unsafe card keys are rejected first.
export function parseReviewSafe(text, parseReview) {
  let data;
  try {
    data = JSON.parse(text);
  } catch (e) {
    return parseReview(text);
  }
  if (isMap(data) && isMap(data.cards)) assertSafeKeys(data.cards, "review.cards");
  return parseReview(text);
}

// Validates a learn state object (already parsed); returns a clean copy or throws naming the bad field.
export function checkLearn(data) {
  if (!isMap(data) || data.v !== 1) throw fail("learn.v", "is not 1");
  // The level is a preference, not structure: a bad value reads as the default instead of refusing the file.
  return {
    level: isLevel(data.level) ? data.level : DEFAULT_LEVEL,
    predict: mapOf(data.predict, "learn.predict", checkPredict),
    // Absent in files written before the step player existed.
    seen: mapOf(data.seen === undefined ? {} : data.seen, "learn.seen", checkSeen),
    steps: mapOf(data.steps, "learn.steps", checkSteps),
    v: 1,
  };
}

// The `sdp-learn` stored value.
export function parseLearn(text) {
  let data;
  try {
    data = JSON.parse(text);
  } catch (e) {
    throw new Error("Invalid progress file: learn state is not JSON");
  }
  return checkLearn(data);
}

export function serializeLearn(learn) {
  const clean = checkLearn(learn);
  return JSON.stringify(clean, null, 1);
}

// The export file: {v, learn, review}, keys sorted. `serializeReview` is review.serializeState.
export function serializeProgress(reviewState, learn, serializeReview) {
  const review = JSON.parse(serializeReview(reviewState));
  return JSON.stringify({ learn: checkLearn(learn), review, v: 1 }, null, 1);
}

// Validates the whole file before anything is replaced. `parseReview` is review.parseState.
// Returns {review, learn} or throws an Error naming the bad field; nothing else is touched.
export function parseProgress(text, parseReview) {
  let data;
  try {
    data = JSON.parse(text);
  } catch (e) {
    throw new Error("Invalid progress file: not JSON");
  }
  if (!isMap(data) || data.v !== 1) throw fail("v", "is not 1");
  if (!("review" in data)) throw fail("review", "is missing");
  if (!("learn" in data)) throw fail("learn", "is missing");
  const review = parseReviewSafe(JSON.stringify(data.review), parseReview);
  return { review, learn: checkLearn(data.learn) };
}
