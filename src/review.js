// Pure spaced-repetition logic (Leitner boxes): no DOM, no clock, no storage. Works as an ES
// module under node; build.py turns it into a classic script (window.Review) for file:// pages.
// Days are integers (see epochDay); the caller supplies "today".

export const INTERVALS = [1, 2, 4, 8, 16];
export const NEW_PER_DAY = 10;
const MAX_BOX = INTERVALS.length;

// Local calendar day number. tzOffsetMinutes is Date.getTimezoneOffset() (positive west of UTC).
export function epochDay(ms, tzOffsetMinutes) {
  return Math.floor((ms - tzOffsetMinutes * 60000) / 86400000);
}

function fnv1a32hex(text) {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h.toString(16).padStart(8, "0");
}

// Identity of a card: its id plus its wording, so an edited question starts fresh.
// Options are taken in data order (buildDeck order), never shuffled order.
export function cardKey(question) {
  const text = [question.question].concat(question.options.map((o) => o.text)).join("\n");
  return question.id + "@" + fnv1a32hex(text);
}

export function emptyState() {
  return { v: 1, cards: {} };
}

// A new card starts in box 1: right moves it to box 2, wrong keeps it in box 1.
// Returns a new state; the input is never mutated.
export function review(state, key, correct, today) {
  const old = state.cards[key];
  const box = correct ? Math.min((old ? old.box : 1) + 1, MAX_BOX) : 1;
  const card = {
    box,
    due: today + INTERVALS[box - 1],
    seen: (old ? old.seen : 0) + 1,
    right: (old ? old.right : 0) + (correct ? 1 : 0),
    last: today,
    introduced: old ? old.introduced : today,
  };
  return { v: 1, cards: { ...state.cards, [key]: card } };
}

// Questions to review now: overdue/due cards first, then new cards up to the daily limit.
export function dueQueue(state, deck, today, newLimit = NEW_PER_DAY) {
  const due = [];
  const fresh = [];
  let introducedToday = 0;
  deck.forEach((q, order) => {
    const card = state.cards[cardKey(q)];
    if (!card) fresh.push(q);
    else if (card.introduced === today) introducedToday++;
    if (card && card.due <= today) due.push({ q, card, order });
  });
  due.sort((a, b) => a.card.due - b.card.due || a.card.box - b.card.box || a.order - b.order);
  const room = Math.max(0, newLimit - introducedToday);
  return due.map((d) => d.q).concat(fresh.slice(0, room));
}

export function stats(state, deck, today) {
  const out = { due: 0, newToday: 0, unseen: 0, boxes: [0, 0, 0, 0, 0], mastered: 0, nextDue: null };
  let introducedToday = 0;
  for (const q of deck) {
    const card = state.cards[cardKey(q)];
    if (!card) {
      out.unseen++;
      continue;
    }
    out.boxes[card.box - 1]++;
    if (card.introduced === today) introducedToday++;
    if (card.due <= today) out.due++;
    else if (out.nextDue === null || card.due < out.nextDue) out.nextDue = card.due;
  }
  out.mastered = out.boxes[MAX_BOX - 1];
  out.newToday = Math.min(out.unseen, Math.max(0, NEW_PER_DAY - introducedToday));
  return out;
}

function isInt(n) {
  return Number.isInteger(n);
}

function checkCard(key, c) {
  const bad = (what) => new Error("Invalid progress file: card " + key + " has " + what);
  if (c === null || typeof c !== "object") throw bad("no data");
  if (!isInt(c.box) || c.box < 1 || c.box > MAX_BOX) throw bad("a box outside 1-" + MAX_BOX);
  for (const f of ["due", "last", "introduced"]) {
    if (!isInt(c[f])) throw bad("a non-integer " + f);
  }
  for (const f of ["seen", "right"]) {
    if (!isInt(c[f]) || c[f] < 0) throw bad("a bad " + f + " count");
  }
  if (c.right > c.seen) throw bad("more right answers than answers");
}

export function parseState(text) {
  let data;
  try {
    data = JSON.parse(text);
  } catch (e) {
    throw new Error("Invalid progress file: not JSON");
  }
  if (data === null || typeof data !== "object" || data.v !== 1) {
    throw new Error("Invalid progress file: unsupported version (expected v 1)");
  }
  if (data.cards === null || typeof data.cards !== "object" || Array.isArray(data.cards)) {
    throw new Error("Invalid progress file: cards must be an object");
  }
  const cards = {};
  for (const key of Object.keys(data.cards)) {
    checkCard(key, data.cards[key]);
    const c = data.cards[key];
    cards[key] = { box: c.box, due: c.due, seen: c.seen, right: c.right, last: c.last, introduced: c.introduced };
  }
  return { v: 1, cards };
}

// Stable JSON: keys sorted, fixed field order.
export function serializeState(state) {
  const cards = {};
  for (const key of Object.keys(state.cards).sort()) {
    const c = state.cards[key];
    cards[key] = { box: c.box, due: c.due, introduced: c.introduced, last: c.last, right: c.right, seen: c.seen };
  }
  return JSON.stringify({ v: 1, cards }, null, 1);
}
