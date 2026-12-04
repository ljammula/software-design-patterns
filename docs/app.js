(function () {
// Pure quiz logic: no DOM, no clock. Works as an ES module under node;

function mulberry32(seed) {
  let a = seed >>> 0;
  return function next() {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function shuffle(items, seed) {
  const out = items.slice();
  const rand = mulberry32(seed);
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(rand() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

// Every unit check, every choosing scenario, then every concept check, then every note check, in data order.
function buildDeck(bundle) {
  const deck = [];
  for (const unit of bundle.units) {
    unit.checks.forEach((c, i) => {
      deck.push({
        id: unit.id + ":" + i,
        kind: "check",
        level: c.level || unit.level || 2,
        unit: unit.id,
        path: unit.path,
        question: c.question,
        options: c.options,
      });
    });
  }
  for (const p of bundle.paths) {
    for (const s of p.scenarios || []) {
      deck.push({
        id: "scenario:" + s.id,
        kind: "scenario",
        unit: null,
        path: p.id,
        question: s.text,
        options: s.options,
      });
    }
  }
  for (const concept of bundle.concepts || []) {
    concept.checks.forEach((c, i) => {
      deck.push({
        id: "cfg:" + concept.id + ":" + i,
        kind: "practice",
        unit: null,
        concept: concept.id,
        path: "building",
        question: c.question,
        options: c.options,
      });
    });
  }
  for (const note of bundle.notes || []) {
    note.checks.forEach((c, i) => {
      deck.push({
        id: "note:" + note.id + ":" + i,
        kind: "note",
        unit: null,
        note: note.id,
        path: "notes",
        question: c.question,
        options: c.options,
      });
    });
  }
  return deck;
}

function filterDeck(deck, pathId) {
  if (!pathId || pathId === "all") return deck.slice();
  return deck.filter((q) => q.path === pathId);
}

// A copy of the question with its options shuffled (the data lists the right answer first).
function prepareQuestion(q, seed) {
  return { ...q, options: shuffle(q.options, seed) };
}

function buildSession(bundle, pathId, seed) {
  const deck = shuffle(filterDeck(buildDeck(bundle), pathId), seed);
  return deck.map((q, i) => prepareQuestion(q, seed + i + 1));
}

function grade(question, optionIndex) {
  const correctIndex = question.options.findIndex((o) => o.correct);
  return { correct: optionIndex === correctIndex, correctIndex };
}

// results: [{id, correct}]
function score(results) {
  const correct = results.filter((r) => r.correct).length;
  const total = results.length;
  return {
    correct,
    total,
    percent: total === 0 ? 0 : Math.round((100 * correct) / total),
    missed: results.filter((r) => !r.correct).map((r) => r.id),
  };
}

window.Quiz = { mulberry32, shuffle, buildDeck, filterDeck, prepareQuestion, buildSession, grade, score };
})();
(function () {
// Pure storage logic for the two progress keys: no DOM, no global. The caller passes the storage object (the
// browser's localStorage, or a fake in tests) and the parse and serialize functions. Works as an ES module under
// node; build.py turns it into a classic script (window.Persist).

const KEYS = { review: "sdp-review", learn: "sdp-learn" };
const UNAVAILABLE = "Progress can't be saved in this browser; export it before leaving.";

function read(storage, key) {
  try {
    return { ok: true, raw: storage.getItem(key) };
  } catch (e) {
    return { ok: false, raw: null };
  }
}

// Copies an unreadable value to the first free "<key>-corrupt" or "<key>-corrupt-<n>" name, never overwriting a
// copy; a copy that already holds the same value is reused, so reloading does not pile up copies. Returns the name
// the value is kept under, or null when no copy could be written.
function keepCorrupt(storage, key, raw) {
  try {
    let name = key + "-corrupt";
    for (let n = 1; ; n++) {
      const have = storage.getItem(name);
      if (have === null) break;
      if (have === raw) return name;
      name = key + "-corrupt-" + n;
    }
    storage.setItem(name, raw);
    return name;
  } catch (e) {
    return null;
  }
}

function describeProblems(kept, lost) {
  const notes = [];
  if (kept.length) {
    const where = kept.map((k) => k.key + " (kept as " + k.name + ")").join(", ");
    notes.push("Saved progress could not be read: " + where + ". This page started empty.");
  }
  if (lost.length) {
    notes.push("Saved progress could not be read (" + lost.join(", ") + ") and could not be copied first. " +
      "Progress will not be saved over it in this session; export it before leaving.");
  }
  return notes.join(" ");
}

// codecs: {review: {parse, empty}, learn: {parse, empty}}. Returns
// {values, hadStored, canSave, blocked (keys never to be written this session), notice}.
function load(storage, codecs) {
  const out = { values: {}, hadStored: false, canSave: true, blocked: [], notice: "" };
  const kept = [];
  const lost = [];
  for (const part of ["review", "learn"]) {
    const key = KEYS[part];
    const got = read(storage, key);
    out.values[part] = codecs[part].empty;
    if (!got.ok) {
      out.canSave = false;
      continue;
    }
    if (got.raw === null) continue;
    out.hadStored = true;
    try {
      out.values[part] = codecs[part].parse(got.raw);
    } catch (e) {
      const name = keepCorrupt(storage, key, got.raw);
      if (name) kept.push({ key, name });
      else {
        lost.push(key);
        out.blocked.push(key);
      }
    }
  }
  out.notice = (out.canSave ? [] : [UNAVAILABLE]).concat(describeProblems(kept, lost)).filter(Boolean).join(" ");
  return out;
}

// entries: [{key, serialize, value}] in write order. Every value is serialized before anything is written, so a
// serialization error writes nothing and leaves saving enabled. A blocked key is never written.
// Returns {saved, canSave, message}; `skipped` is set when no key was written because every key is blocked.
function save(storage, blocked, entries) {
  let texts;
  try {
    texts = entries.map((e) => e.serialize(e.value));
  } catch (e) {
    return { saved: false, canSave: true, message: "Progress could not be saved: " + e.message };
  }
  const toWrite = entries.map((e, i) => ({ key: e.key, text: texts[i] })).filter((e) => !blocked.includes(e.key));
  if (toWrite.length === 0) return { saved: false, skipped: true, canSave: true, message: "" };
  try {
    toWrite.forEach((e) => storage.setItem(e.key, e.text));
  } catch (e) {
    return { saved: false, canSave: false, message: UNAVAILABLE };
  }
  return { saved: true, canSave: true, message: "" };
}

function ownedKey(name) {
  return Object.values(KEYS).some((key) => name === key || name.startsWith(key + "-corrupt"));
}

// Removes both keys and every kept "-corrupt" copy; nothing else in the storage is touched. Every removal is tried;
// returns true only when all of them (and the listing) succeeded.
function erase(storage) {
  let names;
  try {
    names = [];
    for (let i = 0; i < storage.length; i++) names.push(storage.key(i));
  } catch (e) {
    return false;
  }
  let ok = true;
  names.filter((name) => name !== null && ownedKey(name)).forEach((name) => {
    try {
      storage.removeItem(name);
    } catch (e) {
      ok = false;
    }
  });
  return ok;
}

window.Persist = { KEYS, UNAVAILABLE, keepCorrupt, load, save, erase };
})();
(function () {
// Pure spaced-repetition logic (Leitner boxes): no DOM, no clock, no storage. Works as an ES
// Days are integers (see epochDay); the caller supplies "today".

const INTERVALS = [1, 2, 4, 8, 16];
const NEW_PER_DAY = 10;
const MAX_BOX = INTERVALS.length;

// Local calendar day number. tzOffsetMinutes is Date.getTimezoneOffset() (positive west of UTC).
function epochDay(ms, tzOffsetMinutes) {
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
function cardKey(question) {
  const text = [question.question].concat(question.options.map((o) => o.text)).join("\n");
  return question.id + "@" + fnv1a32hex(text);
}

function emptyState() {
  return { v: 1, cards: {} };
}

// A new card starts in box 1: right moves it to box 2, wrong keeps it in box 1.
// Returns a new state; the input is never mutated.
function review(state, key, correct, today) {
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
function dueQueue(state, deck, today, newLimit = NEW_PER_DAY) {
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

function stats(state, deck, today) {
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

function parseState(text) {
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
function serializeState(state) {
  const cards = {};
  for (const key of Object.keys(state.cards).sort()) {
    const c = state.cards[key];
    cards[key] = { box: c.box, due: c.due, introduced: c.introduced, last: c.last, right: c.right, seen: c.seen };
  }
  return JSON.stringify({ v: 1, cards }, null, 1);
}

window.Review = { INTERVALS, NEW_PER_DAY, epochDay, cardKey, emptyState, review, dueQueue, stats, parseState, serializeState };
})();
(function () {
// Pure pattern search: no DOM. Works as an ES module under node;

function text(value) {
  return typeof value === "string" ? value.toLowerCase() : "";
}

function textList(value) {
  return Array.isArray(value) ? value.map(text).filter(Boolean) : [];
}

function fields(unit) {
  const id = text(unit.id);
  return {
    title: text(unit.title),
    names: textList(unit.aliases).concat([id, id.replace(/_/g, " ")]),
    canonical: text(unit.canonical),
    summary: text(unit.summary),
    rest: [text(unit.problem), text(unit.use_when)],
  };
}

// Best single score of one token on one unit; 0 means no match.
function tokenScore(token, f) {
  if (f.title.startsWith(token)) return 10;  // a title beats an alias ("plan": Planning over plan-then-execute)
  if (f.names.some((n) => n.startsWith(token))) return 8;
  if (f.title.includes(token) || f.names.some((n) => n.includes(token)) || f.canonical.includes(token)) return 4;
  if (f.summary.includes(token)) return 2;
  if (f.rest.some((s) => s.includes(token))) return 1;
  return 0;
}

function unitScore(tokens, unit) {
  const f = fields(unit);
  let total = 0;
  for (const token of tokens) {
    const s = tokenScore(token, f);
    if (s === 0) return 0;
    total += s;
  }
  return total;
}

// Unit ids matching every whitespace-separated token, best first; ties keep input order.
function rank(query, units) {
  const tokens = text(query).split(/\s+/).filter(Boolean);
  if (tokens.length === 0) return units.map((u) => u.id);
  return units
    .map((unit, i) => ({ id: unit.id, i, score: unitScore(tokens, unit) }))
    .filter((r) => r.score > 0)
    .sort((a, b) => b.score - a.score || a.i - b.i)
    .map((r) => r.id);
}

function statusText(shown, total, topTitle) {
  if (shown === 0) return "No pattern matches";
  if (shown === total) return total + " patterns";
  return shown + " of " + total + " patterns; top match: " + topTitle;
}

// The line under the search box naming the planned (not yet written) patterns that match; empty when none do.
function plannedLine(titles) {
  if (titles.length === 0) return "";
  return "Planned, not written yet: " + titles.join(", ");
}

window.Search = { rank, statusText, plannedLine };
})();
(function () {
// The first and last sections of a unit: the timed walkthrough and the prompt to learn more with an LLM.
// No DOM access: the caller passes its element factory `h(tag, attrs, ...children)`, so node can test it.
// Every value goes in as a text node. Works as an ES module under node; build.py turns it into window.Explain.

function walkthroughTitle(explain) {
  return "Explain it in 10 minutes (about " + explain.minutes + " min)";
}

function walkthroughBlock(h, explain) {
  return h("ol", { class: "walkthrough" }, explain.steps.map((step) =>
    h("li", {}, step.title + " ", h("span", { class: "muted", text: "(" + step.minutes + " min)" }))));
}

// `copyButton(codeEl, text)` is the page's copy helper.
function learnPromptBlock(h, text, copyButton) {
  const codeEl = h("code", { text });
  return h("div", { class: "learn-prompt" },
    h("p", { class: "muted", text: "Paste this into an LLM chat to be taught the pattern step by step." }),
    h("pre", { class: "flow", tabindex: "0" }, codeEl),
    h("p", { class: "example-actions" }, copyButton(codeEl, text)));
}

// Step 6, Explain back: the pitch prompt, then the rubric as a self-check list of checkboxes. `idPrefix` makes
// each checkbox id unique on the page. Nothing is stored and nothing is timed.
function pitchBlock(h, pitch, idPrefix) {
  const items = pitch.rubric.map((line, i) => {
    const id = idPrefix + "-" + i;
    return h("li", {}, h("input", { type: "checkbox", id }), " ", h("label", { for: id, text: line }));
  });
  return h("div", { class: "pitch" },
    h("p", { class: "pitch-prompt", text: pitch.prompt }),
    h("p", { class: "muted", text: "Say it aloud, then tick what you covered." }),
    h("ul", { class: "rubric" }, items));
}

window.Explain = { walkthroughTitle, walkthroughBlock, learnPromptBlock, pitchBlock };
})();
(function () {
// Pure prediction logic: no DOM, no clock, no storage. Works as an ES module under node;

// predict: {question, options:[{text, correct, why}]}; index: the option the reader picked.
function gradePrediction(predict, index) {
  const correctIndex = predict.options.findIndex((o) => o.correct);
  return { correct: index === correctIndex, correctIndex };
}

// The last non-empty line of a recorded block, trimmed: the line that states the outcome.
function outcomeLine(block) {
  const lines = block.split("\n").map((l) => l.trim()).filter(Boolean);
  return lines.length ? lines[lines.length - 1] : "";
}

// The words after a reveal, shared by the page and the live region: what was predicted, what the run recorded,
// and one plain verdict word.
function feedback(predict, index, withoutBlock) {
  const correct = gradePrediction(predict, index).correct;
  return {
    predicted: "You predicted: " + predict.options[index].text + ".",
    recorded: "The recorded run: " + outcomeLine(withoutBlock) + ".",
    verdict: correct ? "Right" : "Not this time",
    correct,
  };
}

// The sentence the live region announces after a reveal.
function announcement(predict, index, withoutBlock) {
  const f = feedback(predict, index, withoutBlock);
  return f.predicted + " " + f.recorded + " " + f.verdict + ".";
}

// A hero pattern's recorded `without` run should have at least this many steps to be worth playing; a run with fewer
// than MIN_PLAYABLE_STEPS cannot be played at all (a gate needs a step before it).
const HERO_MIN_STEPS = 6;
const MIN_PLAYABLE_STEPS = 2;

// The first id whose run has at least HERO_MIN_STEPS steps, else the first with MIN_PLAYABLE_STEPS, else the first id.
// Without `stepCounts` ({id: steps in the pattern's without run}) it is the first id.
function playable(ids, stepCounts) {
  if (!stepCounts) return ids[0];
  const has = (n) => ids.find((id) => (stepCounts[id] || 0) >= n);
  return has(HERO_MIN_STEPS) || has(MIN_PLAYABLE_STEPS) || ids[0];
}

// Which pattern the hero asks about: the first, in the given order, whose prediction is unanswered here;
// when all are answered, the pattern of the earliest due card (or the first pattern when nothing is due).
// Where `stepCounts` is given, a pattern with a long enough run is preferred (see `playable`).
function heroChoice(unitIds, answered, dueUnitId, stepCounts) {
  if (unitIds.length === 0) return null;
  const open = unitIds.filter((id) => !answered[id]);
  if (open.length > 0) return playable(open, stepCounts);
  if (dueUnitId && unitIds.includes(dueUnitId)) return dueUnitId;
  return playable(unitIds, stepCounts);
}

// The second half of the hero line.
function startedLine(started, total) {
  return started + " of " + total + (total === 1 ? " pattern" : " patterns") + " started.";
}

// The whole hero for one pattern, built from that pattern's own data with the caller's element factory
// `h(tag, attrs, ...children)`: its lane strip, setup, question, options host, recorded run (both arms, conclusion,
// command, why prompt), live region and links. Nothing is carried over from another pattern's hero.
function heroBlock(h, unit) {
  const run = unit.run;
  const id = unit.id;
  const strip = h("ul", { class: "strip", "data-lanes": String(unit.lanes.length), "aria-label": "Lanes: " + unit.lanes.join(", ") },
    unit.lanes.map((name) => h("li", { class: "cell", text: name })));
  const whyPrompt = unit.predict.why_prompt
    ? h("details", { class: "why-prompt" }, h("summary", { text: unit.predict.why_prompt }), h("p", { text: unit.predict.why_answer }))
    : null;
  const reveal = h("div", { class: "reveal" },
    h("div", { class: "arms" }, h("pre", { class: "run arm without", tabindex: "0", text: run.without }),
      h("pre", { class: "run arm with", tabindex: "0", text: run.with })),
    run.conclusion.length ? h("pre", { class: "run conclusion", tabindex: "0", text: run.conclusion.join("\n\n") }) : null,
    h("p", { class: "muted" }, "Recorded by ", h("code", {}, run.command)),
    whyPrompt);
  return [
    h("div", { class: "hero-pattern" }, strip, " ", h("a", { href: "#u-" + id, text: unit.title })),
    run.setup.length ? h("pre", { class: "run setup", tabindex: "0", "aria-label": "Setup", text: run.setup.join("\n\n") }) : null,
    h("figure", { class: "hero-run", "data-pattern": id }),
    h("h1", { class: "predict-q", id: "hero-q", text: unit.predict.question }),
    h("div", { class: "predict", "data-pattern": id }),
    reveal,
    h("p", { class: "live", role: "status", "aria-live": "polite" }),
    h("p", { class: "hero-status", id: "hero-status", hidden: "" }),
    h("p", { class: "hero-link" }, h("a", { href: "#u-" + id, text: "Open the full unit" })),
  ];
}

window.Predict = { gradePrediction, outcomeLine, feedback, announcement, HERO_MIN_STEPS, MIN_PLAYABLE_STEPS, heroChoice, startedLine, heroBlock };
})();
(function () {
// Pure learning-progress logic: prediction answers, steps done, the progress file, and the
// progress marks. No DOM, no clock, no storage. Works as an ES module under node; build.py turns it into a
// imports nothing and the classic-script conversion stays a plain wrap.

const STEPS = 6;
const DEFAULT_LEVEL = 2;
const MAX_LEVEL = 3;
const MAX_BOX = 5;

function emptyLearn() {
  return { v: 1, predict: {}, steps: {}, seen: {}, level: DEFAULT_LEVEL };
}

function isLevel(n) {
  return Number.isInteger(n) && n >= 1 && n <= MAX_LEVEL;
}

// The reader's level: 1 Basics, 2 Standard, 3 Deep. A missing or bad value reads as the default.
function levelOf(learn) {
  return isLevel(learn.level) ? learn.level : DEFAULT_LEVEL;
}

// Returns a new state with the level set; a value that is not 1, 2 or 3 leaves it as it was.
function setLevel(learn, level) {
  return isLevel(level) ? { ...learn, level } : learn;
}

// Which foldable layers are open at a level: Basics opens the Basics block and the line-by-line glosses, Deep opens
// the Deep dive and the comparison's method notes, Standard folds both and opens the full comparison table (Basics
// folds it and shows the short one). Folding never removes anything: every layer stays in the page.
function layerState(level) {
  return { basics: level === 1, glosses: level === 1, deep: level === MAX_LEVEL, compare: level !== 1 };
}

function cardLevelOf(q) {
  return isLevel(q.level) ? q.level : DEFAULT_LEVEL;
}

// The key of the stretch card: the first card one level above that the reader has not seen yet, or null. `cards` is
// the review state's card map and `keyOf` its card key. A review session picks it once and keeps it (see reviewDeck).
function pickStretch(deck, level, cards, keyOf) {
  const unseen = deck.find((q) => cardLevelOf(q) === level + 1 && !cards[keyOf(q)]);
  return unseen ? keyOf(unseen) : null;
}

// The cards a review draws from at a level: every card at or below it, every card the reader has already seen (it is
// scheduled, so it stays due), and the stretch card. Pass the session's stretch key (a key, or null for none) to keep
// the deck the same size while the session runs; leave it out to pick one now.
function reviewDeck(deck, level, cards, keyOf, stretchKey) {
  const stretch = stretchKey === undefined ? pickStretch(deck, level, cards, keyOf) : stretchKey;
  return deck.filter((q) => cardLevelOf(q) <= level || cards[keyOf(q)] || keyOf(q) === stretch);
}

// A level choice. The level is saved together with the first answer, not before: until the reader answers something
// nothing is stored in the browser (the "stored only after the first answer" promise), so a level picked before any
// answer lasts for the visit and is lost on reload. Returns {learn, save}; `save` says whether to write storage now.
function chooseLevel(learn, level, hadStored) {
  return { learn: setLevel(learn, level), save: hadStored && isLevel(level) };
}

// {choice, correct, sure, day}; returns a new state.
function recordPredict(learn, id, answer) {
  return { ...learn, predict: { ...learn.predict, [id]: { ...answer } } };
}

function markStep(learn, id, step) {
  const done = new Set(learn.steps[id] || []);
  done.add(step);
  return { ...learn, steps: { ...learn.steps, [id]: [...done].sort((a, b) => a - b) } };
}

// The step player of a unit has been used in an earlier visit (or this one): the next visit fades its sentences.
function markSeen(learn, id) {
  return { ...learn, seen: { ...(learn.seen || {}), [id]: true } };
}

function isSeen(learn, id) {
  return Boolean(learn.seen && learn.seen[id] === true);
}

function stepsDone(learn, id) {
  return (learn.steps[id] || []).slice();
}

// The one wording for counts of cards: "<n> cards ready: <due> due, <new> new", zero parts left out.
function readyLine(due, fresh) {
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
function applyAnswer(reviewState, key, correct, sure, today, reviewFn) {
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
function calibration(results) {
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
function calibrationLinks(wrongIds, deck, unitTitles, noteTitles) {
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
function calibrationLine(cal) {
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
function stripLevel(reviewState, keys) {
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
function stripFill(level, lanes) {
  return Math.ceil((level * lanes) / MAX_BOX);
}

// Answers stored in this browser: card answers plus predictions.
function answerCount(reviewState, learn) {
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
function parseReviewSafe(text, parseReview) {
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
function checkLearn(data) {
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
function parseLearn(text) {
  let data;
  try {
    data = JSON.parse(text);
  } catch (e) {
    throw new Error("Invalid progress file: learn state is not JSON");
  }
  return checkLearn(data);
}

function serializeLearn(learn) {
  const clean = checkLearn(learn);
  return JSON.stringify(clean, null, 1);
}

// The export file: {v, learn, review}, keys sorted. `serializeReview` is review.serializeState.
function serializeProgress(reviewState, learn, serializeReview) {
  const review = JSON.parse(serializeReview(reviewState));
  return JSON.stringify({ learn: checkLearn(learn), review, v: 1 }, null, 1);
}

// Validates the whole file before anything is replaced. `parseReview` is review.parseState.
// Returns {review, learn} or throws an Error naming the bad field; nothing else is touched.
function parseProgress(text, parseReview) {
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

window.Learn = { STEPS, DEFAULT_LEVEL, emptyLearn, levelOf, setLevel, layerState, pickStretch, reviewDeck, chooseLevel, recordPredict, markStep, markSeen, isSeen, stepsDone, readyLine, applyAnswer, calibration, calibrationLinks, calibrationLine, stripLevel, stripFill, answerCount, parseReviewSafe, checkLearn, parseLearn, serializeLearn, serializeProgress, parseProgress };
})();
(function () {
// Pure logic of the "Try the numbers" grid: the recorded sweep rows, the reader's marked cells, and the score. A row is
// {values, cases, correct, completed} as `go run ./cmd/compare` writes it; the sweep's `total` (N) says when the two
// swept counts overlap. A cell is "never stale" when no case returned a stale value; the invariant holds trivially in a
// case whose read never finished, so the cell also shows how many cases finished.

const GRID_PARAMS = 2;

function cellKey(values) {
  return values.join(",");
}

function stale(row) {
  return row.cases - row.correct;
}

function neverStale(row) {
  return stale(row) === 0;
}

function cellWord(row) {
  return neverStale(row) ? "never stale" : "sometimes stale";
}

// More than half of the cases did not finish.
function oftenUnavailable(row) {
  return row.completed * 2 < row.cases;
}

// True when the two swept counts sum to more than the total, so every read set meets every write set.
function overlapGuaranteed(values, total) {
  return values[0] + values[1] > total;
}

// The facts shown in a cell, one line each.
function cellFacts(row, total) {
  const lines = ["stale reads: " + stale(row), "finished: " + row.completed + " of " + row.cases];
  if (total) lines.push(overlapGuaranteed(row.values, total) ? "overlap: guaranteed" : "overlap: no guarantee");
  if (oftenUnavailable(row)) lines.push("often unavailable");
  return lines;
}

// The recorded sweep as a grid: first parameter down the side, second across the top. Null unless it has exactly two
// parameters and a row for every pair.
function grid(sweep) {
  if (!sweep || !Array.isArray(sweep.params) || sweep.params.length !== GRID_PARAMS) return null;
  const [down, across] = sweep.params;
  const byKey = new Map(sweep.rows.map((row) => [cellKey(row.values), row]));
  const cells = down.values.map((d) => across.values.map((a) => byKey.get(cellKey([d, a])) || null));
  if (cells.some((line) => line.some((cell) => cell === null))) return null;
  return { down: down.name, across: across.name, downValues: down.values, acrossValues: across.values, cells };
}

// Score the marks: `marked` lists the keys of the cells the reader expects never to return a stale value. A cell is
// right when the mark agrees with the recorded result. Marks of cells that do not exist are ignored.
function score(sweep, marked) {
  const chosen = new Set(marked);
  const cells = sweep.rows.map((row) => {
    const key = cellKey(row.values);
    return { key, marked: chosen.has(key), clean: neverStale(row), right: chosen.has(key) === neverStale(row) };
  });
  return { right: cells.filter((c) => c.right).length, total: cells.length, cells };
}

function scoreLine(result) {
  return "You marked " + result.right + " of " + result.total + " right.";
}

// What a checked cell says about the reader's mark; no other wording.
function verdictText(cell) {
  const what = cell.marked ? "You marked it: " : "You left it unmarked: ";
  return what + (cell.right ? "right" : "not this time");
}

function names(rows, down, across) {
  const label = (r) => down + "=" + r.values[0] + ", " + across + "=" + r.values[1];
  return rows.map(label).join("; ");
}

// One sentence on each surprise the recorded rows hold, named from the data: a setting with no guarantee that still
// looks clean, and a guaranteed setting that is often unavailable. Empty when the rows hold neither.
function surprises(sweep) {
  const g = grid(sweep);
  if (!g || !sweep.total) return "";
  const rows = sweep.rows;
  const clean = rows.filter((r) => neverStale(r) && !overlapGuaranteed(r.values, sweep.total));
  const slow = rows.filter((r) => overlapGuaranteed(r.values, sweep.total) && oftenUnavailable(r));
  const parts = [];
  if (clean.length) {
    parts.push("A setting with no overlap guarantee can still look clean in a sample, " +
      "because the unlucky schedule was not drawn (" + names(clean, g.down, g.across) + " here).");
  }
  if (slow.length) {
    parts.push("A guaranteed setting can be often unavailable, " +
      "because it waits for more replicas than a fault leaves reachable (" + names(slow, g.down, g.across) + " here).");
  }
  return parts.join(" ");
}

window.Sweep = { cellKey, stale, neverStale, cellWord, oftenUnavailable, overlapGuaranteed, cellFacts, grid, score, scoreLine, verdictText, surprises };
})();
(function () {
// Pure logic of the step player under a unit's sequence diagram: which step is current, moving within bounds, switching
// between the "without" and "with" runs while staying at the same stage, and the faded mode that hides the next
// sentence on a repeat visit. No DOM, no clock, no storage. Works as an ES module under node; build.py turns it into a
//
// A trace is {steps, stages}: a step has {n, at, lane, kind, name, text, stage, to?, input?} and `stage` is an index
// into `stages`, each {tag, label, first, last}. The state is {scenario, index} with `index` counting from 0.

const SCENARIOS = ["without", "with"];

function startState(scenario) {
  return { scenario: SCENARIOS.includes(scenario) ? scenario : SCENARIOS[0], index: 0 };
}

function stepsOf(state, traces) {
  return traces[state.scenario].steps;
}

function clamp(index, length) {
  return Math.max(0, Math.min(length - 1, index));
}

// Moves by `delta` steps and stops at the first and the last step.
function move(state, traces, delta) {
  return { ...state, index: clamp(state.index + delta, stepsOf(state, traces).length) };
}

function first(state) {
  return { ...state, index: 0 };
}

function last(state, traces) {
  return { ...state, index: stepsOf(state, traces).length - 1 };
}

function atFirst(state) {
  return state.index === 0;
}

function atLast(state, traces) {
  return state.index === stepsOf(state, traces).length - 1;
}

function currentStep(state, traces) {
  return stepsOf(state, traces)[state.index];
}

function positionText(state, traces) {
  return "Step " + (state.index + 1) + " of " + stepsOf(state, traces).length;
}

function stageLabel(state, traces) {
  return traces[state.scenario].stages[currentStep(state, traces).stage].label;
}

// The stage of the other run that matches stage `at` of this one: the same tag at the same place among the stages that
// share that tag, else the last stage with the tag, else the closest earlier stage whose tag the other run has. -1 when
// the other run has none of them.
function matchingStage(fromStages, at, toStages) {
  for (let k = at; k >= 0; k--) {
    const tag = fromStages[k].tag;
    const nth = fromStages.slice(0, k).filter((s) => s.tag === tag).length;
    const same = toStages.map((s, i) => (s.tag === tag ? i : -1)).filter((i) => i >= 0);
    if (same.length > 0) return same[Math.min(nth, same.length - 1)];
  }
  return -1;
}

// The index in `to` of the first step of the stage matching the stage that step `index` of `from` is in; 0 when none.
function sameStageIndex(from, index, to) {
  const at = from.steps[index].stage;
  const stage = matchingStage(from.stages, at, to.stages);
  if (stage < 0) return 0;
  const found = to.steps.findIndex((s) => s.n === to.stages[stage].first);
  return found < 0 ? 0 : found;
}

// Switches to the other run (or to `scenario`) and lands on the first step of the same stage.
function toggle(state, traces, scenario) {
  const target = scenario || SCENARIOS[(SCENARIOS.indexOf(state.scenario) + 1) % SCENARIOS.length];
  if (target === state.scenario || !traces[target]) return state;
  return { scenario: target, index: sameStageIndex(traces[state.scenario], state.index, traces[target]) };
}

// The key naming the step whose sentence the reader asked to see; null until they ask.
function stepKey(state) {
  return state.scenario + ":" + state.index;
}

// Faded mode hides the sentence of every step after the first until the reader asks for that one. `revealed` is the
// stepKey they asked for, or null.
function sentenceHidden(faded, state, revealed) {
  return faded && state.index > 0 && revealed !== stepKey(state);
}

// The raw recorded fields of a step, for the Deep level: [[label, value]].
function rawFields(step) {
  const rows = [["step", String(step.n)], ["at", step.at + " ms"], ["lane", step.lane], ["name", step.name]];
  if (step.to) rows.push(["to", step.to]);
  if (step.input) rows.push(["input", step.input]);
  return rows;
}

// ---- Step sentences. trace_view.py writes the same sentences for readers without scripts; the cases in
// tests/fixtures/sentences.json are checked by both, so the two cannot drift.

const SHORT_WORDS = { req: "request", resp: "response", ack: "acknowledgement" };

function nameParts(name) {
  const at = name.indexOf(" ");
  return at < 0 ? [name, ""] : [name.slice(0, at), name.slice(at + 1)];
}

// 'main.writeReq' as 'write request': the package dropped, camel case split, short forms spelled out.
function messageWords(detail) {
  const name = detail.slice(detail.lastIndexOf(".") + 1);
  const words = [];
  let current = "";
  for (const ch of name) {
    if (ch !== ch.toLowerCase() && current) {
      words.push(current);
      current = "";
    }
    current += ch.toLowerCase();
  }
  words.push(current);
  return words.filter((w) => w).map((w) => SHORT_WORDS[w] || w).join(" ");
}

function capitalise(word) {
  return word ? word[0].toUpperCase() + word.slice(1).toLowerCase() : word;
}

function sentenceBody(kind, detail, step, labels) {
  const lane = step.lane;
  const to = step.to || "";
  const message = ["send", "deliver", "drop"].includes(kind) ? messageWords(detail) : "";
  const given = step.input ? ", input " + step.input : "";
  const fault = capitalise(detail || "fault");
  const where = to ? "between " + lane + " and " + to : "on " + lane;
  const bodies = {
    send: lane + " sends " + message + " to " + to + given,
    deliver: to + " receives " + message + " from " + lane + given,
    drop: lane + "'s " + message + " to " + to + " is lost" + given,
    "fault-start": fault + " starts " + where,
    "fault-end": fault + " ends " + where,
    crash: lane + " crashes",
    restart: lane + " restarts",
    mark: "Stage begins: " + (labels[detail] || detail),
    disk: lane + " touches its disk (" + detail + ")",
    result: lane + " reports a result (" + detail + ")",
  };
  return bodies[kind] || lane + ": " + step.name;
}

// One step in plain words. `stages` is the trace's stages ({tag, label, ...}); a mark names its stage by tag.
function sentence(step, stages) {
  const labels = {};
  for (const s of stages) labels[s.tag] = s.label;
  const [kind, detail] = nameParts(step.name);
  let text = sentenceBody(kind, detail, step, labels);
  if (!/[.!?]$/.test(text) && !(kind === "mark" && !step.note)) text += ".";
  if (step.note === "window start") return text + " The recording starts here.";
  return step.note ? text + " Note: " + step.note + "." : text;
}

window.Player = { SCENARIOS, startState, move, first, last, atFirst, atLast, currentStep, positionText, stageLabel, sameStageIndex, toggle, stepKey, sentenceHidden, rawFields, messageWords, sentence };
})();
(function () {
// Pure logic of the hero's playback: which step of the recorded run is shown, when it holds, and what the one control
// does. No DOM, no clock, no storage; the view owns the timer and feeds `tick` every STEP_MS. Works as an ES module under
//
// A trace is the page's {steps, stages}. The gate is the last step before the final stage, the stage that holds the
// outcome: the run plays up to it, then holds until `engage` (the reader has predicted). The state is
// {index, gate, last, open, playing}: `index` counts from 0 over the steps, `open` is true once the gate is passed.

const STEP_MS = 700;

// The index of the step the run holds at: the one just before the first step of the final stage. A run with one stage
// (or a final stage the trace window cut off) holds one step short of the end.
function gateIndex(trace) {
  const steps = trace.steps;
  const final = trace.stages[trace.stages.length - 1];
  const at = trace.stages.length > 1 ? steps.findIndex((s) => s.n === final.first) : -1;
  const gate = at > 0 ? at - 1 : steps.length - 2;
  return Math.max(0, Math.min(gate, steps.length - 1));
}

// `reduced` (prefers-reduced-motion) never plays by itself: it starts on the gate step. `answered` (the reader already
// predicted here) starts on the last step with the gate open.
function start(trace, reduced, answered) {
  const gate = gateIndex(trace);
  const last = trace.steps.length - 1;
  if (answered) return { index: last, gate, last, open: true, playing: false };
  return { index: reduced ? gate : 0, gate, last, open: false, playing: false };
}

// The last index the run may reach now.
function limit(state) {
  return state.open ? state.last : state.gate;
}

function atLimit(state) {
  return state.index >= limit(state);
}

// One step further when playing; it stops playing on arriving at the limit.
function tick(state) {
  if (!state.playing) return state;
  if (atLimit(state)) return { ...state, playing: false };
  const index = state.index + 1;
  return { ...state, index, playing: index < limit(state) };
}

// One step by hand (the reduced-motion control); never past the limit.
function stepOnce(state) {
  return atLimit(state) ? state : { ...state, index: state.index + 1, playing: false };
}

// The reader has predicted: the gate opens and the run goes on to its end (by hand when `reduced`).
function engage(state, reduced) {
  const open = { ...state, open: true };
  return { ...open, playing: !reduced && open.index < open.last };
}

// What the single control does: reduced steps; a playing run pauses; a run at its limit starts over; otherwise it plays.
function press(state, reduced) {
  if (reduced) return stepOnce(state);
  if (state.playing) return { ...state, playing: false };
  if (atLimit(state)) return { ...state, index: 0, playing: true };
  return { ...state, playing: true };
}

function controlLabel(state, reduced) {
  if (reduced) return "Step";
  if (state.playing) return "Pause";
  return atLimit(state) ? "Replay" : "Play";
}

// The control does nothing (shown as unavailable) when the reduced-motion stepping has reached its limit.
function controlDisabled(state, reduced) {
  return reduced && atLimit(state);
}

// True once the run has reached its end after the gate opened: the reveal may show.
function finished(state) {
  return state.open && state.index >= state.last;
}

// The reader moved keyboard focus into the controls: a playing run stops where it is.
function pause(state) {
  return state.playing ? { ...state, playing: false } : state;
}

// The clock runs only while the run is playing, on screen and in a visible tab.
function running(state, env) {
  return state.playing && env.onScreen && env.tabVisible;
}

// The reveal waits only while the run plays on after the gate has opened; in any other state it may show.
function holdsReveal(state) {
  return state.open && state.playing;
}

// Where the run is, for the page and its checks: "playing", "gate" (held, waiting for the prediction), "done" or "paused".
function phase(state) {
  if (finished(state)) return "done";
  if (state.playing) return "playing";
  return !state.open && state.index >= state.gate ? "gate" : "paused";
}

// "Step 3 of 44" for the shown step.
function positionText(state) {
  return "Step " + (state.index + 1) + " of " + (state.last + 1);
}

window.Hero = { STEP_MS, gateIndex, start, limit, atLimit, tick, stepOnce, engage, press, controlLabel, controlDisabled, finished, pause, running, holdsReveal, phase, positionText };
})();
// Page code, shared helpers. Plain scripts below this line share the window.SDP namespace.
(function () {
  "use strict";

  function h(tag, attrs) {
    var el = document.createElement(tag);
    Object.keys(attrs || {}).forEach(function (k) {
      if (k === "text") el.textContent = attrs[k];
      else if (k === "class") el.className = attrs[k];
      else el.setAttribute(k, attrs[k]);
    });
    for (var i = 2; i < arguments.length; i++) {
      var c = arguments[i];
      if (c == null) continue;
      (Array.isArray(c) ? c : [c]).forEach(function (x) {
        el.appendChild(typeof x === "string" ? document.createTextNode(x) : x);
      });
    }
    return el;
  }

  function $(selector, root) { return (root || document).querySelector(selector); }
  function $$(selector, root) { return Array.prototype.slice.call((root || document).querySelectorAll(selector)); }
  function reducedMotion() { return window.matchMedia("(prefers-reduced-motion: reduce)").matches; }
  function today() { return Review.epochDay(Date.now(), new Date().getTimezoneOffset()); }
  function plural(n, word) { return n + " " + word + (n === 1 ? "" : "s"); }

  function fmtDay(day) {
    return new Date(day * 86400000).toLocaleDateString("en-US", { timeZone: "UTC", month: "short", day: "numeric", year: "numeric" });
  }

  var LEVEL_WORDS = ["", "Basics", "Standard", "Deep"];
  var LEVEL_DOTS = ["", "\u25cf\u25cb\u25cb", "\u25cf\u25cf\u25cb", "\u25cf\u25cf\u25cf"];

  // The level marker of a quiz card: filled dots and the word.
  function levelMark(level) {
    if (!LEVEL_WORDS[level]) return null;
    return h("span", { class: "level-mark", "data-level": String(level) },
      h("span", { "aria-hidden": "true", text: LEVEL_DOTS[level] }), " " + LEVEL_WORDS[level]);
  }

  var data = JSON.parse(document.getElementById("sdp-data").textContent);
  var byId = {};
  data.units.forEach(function (u) { byId[u.id] = u; });

  // state: what is stored in this browser. listeners run after any change to it.
  window.SDP = {
    h: h, $: $, $$: $$, reducedMotion: reducedMotion, today: today, plural: plural, fmtDay: fmtDay, levelMark: levelMark,
    data: data, unitsById: byId,
    deck: Quiz.buildDeck({ units: data.units, paths: [], notes: data.notes || [] }),
    state: { review: Review.emptyState(), learn: Learn.emptyLearn(), canSave: true, hadStored: false, blocked: [], notice: "" },
    resetters: [],
    listeners: [],
    onChange: function (fn) { window.SDP.listeners.push(fn); },
    changed: function () { window.SDP.listeners.forEach(function (fn) { fn(); }); },
  };
}());
// Page code, the browser's storage. Two keys, written only after the first answer. The rules (a corrupt value is
// copied to a free "-corrupt" name and never erased, a copy that cannot be written blocks saving over that key) are
// in persist.js, which node tests with a fake storage; this file only connects it to localStorage and the page state.
(function () {
  "use strict";
  var S = window.SDP;
  var SAVE_ERROR = "Progress could not be saved:";

  function storage() {
    try { return window.localStorage; } catch (e) {
      var down = function () { throw new Error("storage unavailable"); };
      return { getItem: down, setItem: down, removeItem: down, key: down, length: 0 };
    }
  }

  var codecs = {
    review: { parse: function (text) { return Learn.parseReviewSafe(text, Review.parseState); }, empty: Review.emptyState() },
    learn: { parse: Learn.parseLearn, empty: Learn.emptyLearn() },
  };

  function load() {
    var out = Persist.load(storage(), codecs);
    S.state.review = out.values.review;
    S.state.learn = out.values.learn;
    S.state.canSave = out.canSave;
    S.state.hadStored = out.hadStored;
    S.state.blocked = out.blocked;
    S.state.notice = out.notice;
  }

  // Returns true when this call wrote the first stored value.
  function save() {
    if (!S.state.canSave) return false;
    var result = Persist.save(storage(), S.state.blocked, [
      { key: Persist.KEYS.learn, serialize: Learn.serializeLearn, value: S.state.learn },
      { key: Persist.KEYS.review, serialize: Review.serializeState, value: S.state.review },
    ]);
    if (!result.saved) {
      if (result.message) {
        S.state.canSave = result.canSave;
        S.state.notice = result.message;
      }
      return false;
    }
    if (S.state.notice.indexOf(SAVE_ERROR) === 0) S.state.notice = "";
    var first = !S.state.hadStored;
    S.state.hadStored = true;
    return first;
  }

  // Removes both keys and the kept copies; the page starts empty and the notice is cleared. When a removal fails the
  // state is left as it was and false is returned.
  function erase() {
    if (!Persist.erase(storage())) return false;
    S.state.review = Review.emptyState();
    S.state.learn = Learn.emptyLearn();
    S.state.hadStored = false;
    S.state.blocked = [];
    S.state.notice = "";
    return true;
  }

  S.store = { load: load, save: save, erase: erase };
}());
// Page code, predict-then-reveal: the hero and step 1 and 2 of each unit. The static page holds the options as
// <details> and the recorded run in the open; scripts hide the run until the reader has predicted.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;
  var PRINT_MS = 1200;

  function option(name, text, index) {
    var input = h("input", { type: "radio", name: name, value: String(index) });
    return h("label", { class: "option" }, input, h("span", { text: text }));
  }

  // Which button was pressed is recorded in its click handler; unknown means guessing.
  function submit(text, sure, press) {
    var button = h("button", { type: "submit", "data-sure": sure ? "1" : "0", text: text });
    button.addEventListener("click", function () { press(sure); });
    return button;
  }

  function buildForm(scope, unit, onPick) {
    var question = S.$(".predict-q", scope);
    question.id = question.id || "pq-" + scope.dataset.scope;
    var name = "pred-" + scope.dataset.scope;
    var pressed = false;
    var press = function (sure) { pressed = sure; };
    var group = h("div", { role: "radiogroup", "aria-labelledby": question.id, class: "radios" },
      unit.predict.options.map(function (o, i) { return option(name, o.text, i); }));
    var hint = h("p", { class: "hint", role: "status" });
    var form = h("form", { class: "predict-form" }, group,
      h("p", { class: "actions" }, submit("Run it, I'm sure", true, press), " ", submit("Run it, I'm guessing", false, press)), hint);
    form.addEventListener("keydown", function (event) {
      if (event.key === "Enter" && event.target.type === "radio") event.preventDefault();
    });
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var picked = S.$("input:checked", form);
      var sure = pressed;
      pressed = false;
      if (!picked) { hint.textContent = "Pick one option first."; return; }
      onPick(Number(picked.value), sure);
    });
    return form;
  }

  function verdict(unit, answer) {
    var grade = Predict.gradePrediction(unit.predict, answer.choice);
    var f = Predict.feedback(unit.predict, answer.choice, unit.run.without);
    var picked = unit.predict.options[answer.choice];
    var right = unit.predict.options[grade.correctIndex];
    var rows = [
      h("p", { class: "your-pick", text: f.predicted + " " + f.recorded }),
      h("p", { class: grade.correct ? "why right" : "why wrong" }, h("strong", { text: f.verdict + "." }), " " + picked.why),
    ];
    if (!grade.correct) {
      rows.push(h("p", { class: "why right", text: "Right answer: " + right.text + ". " + right.why }));
    }
    return h("div", { class: "verdict" }, rows);
  }

  function play(reveal) {
    if (S.reducedMotion()) return;
    reveal.classList.add("printing");
    window.setTimeout(function () { reveal.classList.remove("printing"); }, PRINT_MS + 50);
  }

  // `fresh` is true right after the reader's own prediction: the reveal plays and takes focus, since the form
  // that held it is gone.
  function showReveal(reveal, fresh) {
    reveal.hidden = false;
    if (!fresh) return;
    play(reveal);
    reveal.setAttribute("tabindex", "-1");
    reveal.focus();
  }

  // In the hero the recorded run plays on after a prediction, and the reveal waits until it has stopped.
  function showAnswered(scope, unit, answer, fresh) {
    var host = S.$(".predict", scope);
    var reveal = S.$(".reveal", scope);
    host.replaceChildren(verdict(unit, answer));
    runHint(scope, false);
    S.$(".live", scope).textContent = Predict.announcement(unit.predict, answer.choice, unit.run.without);
    var wait = fresh && scope.id === "hero" && S.heroView.hold(function (byItself) { showReveal(reveal, byItself); });
    if (wait) reveal.hidden = true;
    else showReveal(reveal, fresh);
  }

  function record(scope, unit, choice, sure) {
    var grade = Predict.gradePrediction(unit.predict, choice);
    var answer = { choice: choice, correct: grade.correct, day: S.today(), sure: sure };
    var learn = Learn.recordPredict(S.state.learn, unit.id, answer);
    learn = Learn.markStep(Learn.markStep(learn, unit.id, 1), unit.id, 2);
    S.state.learn = learn;
    S.progress.afterSave(S.store.save());
    showAnswered(scope, unit, answer, true);
    S.changed();
  }

  // Step 2 of a unit says what to do while its run is hidden.
  function runHint(scope, show) {
    var step = S.$(".step[data-step='2']", scope);
    if (!step) return;
    var hint = S.$(".run-hint", step);
    if (!hint) {
      hint = h("p", { class: "run-hint muted", text: "Make your prediction in step 1 to see the recorded run." });
      var reveal = S.$(".reveal", step);
      reveal.parentNode.insertBefore(hint, reveal);
    }
    hint.hidden = !show;
  }

  function initScope(scope) {
    var unit = S.unitsById[scope.dataset.pattern];
    var answer = S.state.learn.predict[unit.id];
    runHint(scope, !answer);
    var reveal = S.$(".reveal", scope);
    reveal.classList.remove("printing");
    reveal.removeAttribute("tabindex");
    if (answer) { showAnswered(scope, unit, answer, false); return; }
    S.$(".reveal", scope).hidden = true;
    S.$(".live", scope).textContent = "";
    S.$(".predict", scope).replaceChildren(buildForm(scope, unit, function (choice, sure) { record(scope, unit, choice, sure); }));
  }

  // Replaces the hero's content with another pattern's own: its strip, setup, question and whole recorded run.
  function fillHero(hero, unit) {
    hero.dataset.pattern = unit.id;
    hero.replaceChildren.apply(hero, Predict.heroBlock(h, unit).filter(Boolean));
  }

  function chooseHero(heroId, rebuild) {
    var hero = S.$("#hero");
    if (!hero) return;
    if (rebuild || hero.dataset.pattern !== heroId) fillHero(hero, S.unitsById[heroId]);
    initScope(hero);
  }

  function dueUnitId() {
    var today = S.today();
    var best = null;
    S.deck.forEach(function (q) {
      var card = S.state.review.cards[Review.cardKey(q)];
      if (card && card.due <= today && (best === null || card.due < best.due)) best = { due: card.due, unit: q.unit };
    });
    return best ? best.unit : null;
  }

  S.predictView = {
    // `rebuild` (after an erase or an import) always rebuilds the hero from data, which drops a running print
    // animation and the reveal's focus attribute along with the old elements.
    init: function (opts) {
      var ids = S.data.units.map(function (u) { return u.id; });
      var counts = {};
      S.data.units.forEach(function (u) { counts[u.id] = u.trace ? u.trace.without.steps.length : 0; });
      var choice = Predict.heroChoice(ids, S.state.learn.predict, dueUnitId(), counts);
      if (choice) chooseHero(choice, !!(opts && opts.rebuild));
      S.$$(".unit").forEach(initScope);
    },
  };
}());
// Page code, quiz cards: the review session and each unit's Practise step. One question at a time, two submit
// buttons (sure, guessing), the why for the chosen and the right option, and a closing line.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;
  var uid = 0;

  function prepared(card, seed) {
    var q = Quiz.prepareQuestion(card, seed);
    q.base = card;
    return q;
  }

  function renderAsk(q, position, total, onAnswer) {
    uid++;
    var name = "card-" + uid;
    var labelId = "card-q-" + uid;
    var radios = q.options.map(function (o, i) {
      return h("label", { class: "option" }, h("input", { type: "radio", name: name, value: String(i) }), h("span", { text: o.text }));
    });
    var hint = h("p", { class: "hint", role: "status" });
    var pressed = false;
    // Which button was pressed is recorded in its click handler; unknown means guessing.
    function submitButton(text, sure) {
      var button = h("button", { type: "submit", "data-sure": sure ? "1" : "0", text: text });
      button.addEventListener("click", function () { pressed = sure; });
      return button;
    }
    var form = h("form", { class: "card-form" },
      h("p", { class: "card-count", text: "Question " + position + " of " + total }),
      S.levelMark(q.base.level),
      h("p", { class: "q-text", id: labelId, text: q.question }),
      h("div", { role: "radiogroup", "aria-labelledby": labelId, class: "radios" }, radios),
      h("p", { class: "actions" }, submitButton("Check, I'm sure", true), " ", submitButton("Check, I'm guessing", false)),
      hint);
    form.addEventListener("keydown", function (event) {
      if (event.key === "Enter" && event.target.type === "radio") event.preventDefault();
    });
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var picked = S.$("input:checked", form);
      var sure = pressed;
      pressed = false;
      if (!picked) { hint.textContent = "Pick one option first."; return; }
      onAnswer(Number(picked.value), sure);
    });
    return form;
  }

  function renderFeedback(q, index, grade, outcome, hasNext, onNext) {
    var chosen = q.options[index];
    var right = q.options[grade.correctIndex];
    var rows = [h("p", { class: grade.correct ? "why right" : "why wrong" }, h("strong", { text: grade.correct ? "Right." : "Not this time." }), " " + chosen.why)];
    if (!grade.correct) rows.push(h("p", { class: "why right", text: "Right answer: " + right.text + ". " + right.why }));
    if (outcome.requeue) rows.push(h("p", { class: "muted", text: "This card returns at the end of this session." }));
    var next = h("button", { type: "button", text: hasNext ? "Next question" : "Finish" });
    next.addEventListener("click", onNext);
    return h("div", { class: "feedback" }, rows, h("p", { class: "actions" }, next));
  }

  function nextDueLine() {
    var stats = Review.stats(S.state.review, reviewDeck(), S.today());
    if (stats.nextDue === null) return "No card is scheduled yet.";
    var days = stats.nextDue - S.today();
    return "Next card due " + S.fmtDay(stats.nextDue) + " (" + (days === 1 ? "tomorrow" : "in " + S.plural(days, "day")) + ").";
  }

  function closingLine(results) {
    return "Session finished: " + S.plural(results.length, "answer") + ". " +
      Learn.calibrationLine(Learn.calibration(results)) + ". " + nextDueLine();
  }

  // The links under the closing line: the cards answered sure and wrong; empty when there were none.
  function wrongLinks(results) {
    var unitTitles = {};
    var noteTitles = {};
    S.data.units.forEach(function (u) { unitTitles[u.id] = u.title; });
    S.data.notes.forEach(function (n) { noteTitles[n.id] = n.title; });
    var found = Learn.calibrationLinks(Learn.calibration(results).wrong, S.deck, unitTitles, noteTitles);
    if (found.length === 0) return null;
    return h("p", { class: "calibration" }, "Sure and wrong: ",
      found.map(function (l) { return h("a", { href: l.href, text: l.text }); }));
  }

  // Runs `cards` (deck cards) in `host`; onDone(results) after the closing line is shown.
  function runSession(host, cards, seed, onDone) {
    var queue = cards.map(function (c, i) { return prepared(c, seed + i); });
    var results = [];
    var position = 0;
    var requeued = 0;

    function show() {
      if (position >= queue.length) {
        var end = h("p", { class: "session-end", tabindex: "-1", text: closingLine(results) });
        var links = wrongLinks(results);
        host.replaceChildren.apply(host, links ? [end, links] : [end]);
        end.focus();
        onDone(results);
        return;
      }
      var q = queue[position];
      host.replaceChildren(renderAsk(q, position + 1, queue.length, function (index, sure) { answer(q, index, sure); }));
      var question = S.$(".q-text", host);
      question.setAttribute("tabindex", "-1");
      question.focus();
    }

    function answer(q, index, sure) {
      var grade = Quiz.grade(q, index);
      var key = Review.cardKey(q.base);
      var outcome = Learn.applyAnswer(S.state.review, key, grade.correct, sure, S.today(), Review.review);
      S.state.review = outcome.state;
      results.push({ id: q.id, correct: grade.correct, sure: sure });
      if (outcome.requeue) { queue.push(prepared(q.base, seed + 100 + requeued++)); }
      S.progress.afterSave(S.store.save());
      S.changed();
      position++;
      host.replaceChildren(renderFeedback(q, index, grade, outcome, position < queue.length, show));
      S.$(".feedback button", host).focus();
    }

    show();
  }

  // The cards a review draws from at the reader's level (see Learn.reviewDeck).
  // While a review session runs its stretch card is fixed (session.stretch, a key or null), so the deck and the counts
  // do not move under the reader as they answer. Outside a session it is picked afresh.
  var session = null;

  function reviewDeck() {
    var level = Learn.levelOf(S.state.learn);
    return Learn.reviewDeck(S.deck, level, S.state.review.cards, Review.cardKey, session ? session.stretch : undefined);
  }

  function unitCards(pid) {
    return S.deck.filter(function (q) { return q.unit === pid; });
  }

  function initPractise(host) {
    var pid = host.dataset.pattern;
    var live = h("div", { class: "practise-live" });
    var start = h("button", { type: "button", text: "Start the questions" });
    var scratch = h("div");
    S.$(".practice", host).hidden = true;
    start.addEventListener("click", function () {
      start.hidden = true;
      runSession(scratch, unitCards(pid), S.today() * 1000, function () {
        S.state.learn = Learn.markStep(S.state.learn, pid, 5);
        S.progress.afterSave(S.store.save());
        S.changed();
        start.hidden = false;
        start.textContent = "Ask them again";
      });
    });
    host.appendChild(live);
    live.appendChild(h("p", {}, start));
    live.appendChild(scratch);
  }

  function startReview() {
    var host = S.$("#review-app");
    session = { stretch: Learn.pickStretch(S.deck, Learn.levelOf(S.state.learn), S.state.review.cards, Review.cardKey) };
    var queue = Review.dueQueue(S.state.review, reviewDeck(), S.today());
    if (queue.length === 0) {
      session = null;
      host.replaceChildren(h("p", { text: "Nothing is due. " + nextDueLine() }));
      return;
    }
    runSession(host, queue, S.today() * 1000 + 500, function () { session = null; S.changed(); });
  }

  function counts() {
    var stats = Review.stats(S.state.review, reviewDeck(), S.today());
    return { due: stats.due, fresh: stats.newToday, unseen: stats.unseen };
  }

  function readyCount() {
    var n = counts();
    return n.due + n.fresh;
  }

  function renderStats() {
    var n = counts();
    S.$("#review-stats").textContent = Learn.readyLine(n.due, n.fresh) + ". " + S.plural(reviewDeck().length, "card") + " in all.";
    var notice = S.$("#review-notice");
    notice.hidden = !S.state.notice;
    notice.textContent = S.state.notice;
    S.$("#nav-review").textContent = "Review (" + (n.due + n.fresh) + " ready)";
  }

  S.cardsView = {
    counts: counts,
    init: function () {
      S.$$(".practise").forEach(initPractise);
      if (!S.$("#review")) return;
      S.$("#review").hidden = false;
      S.$("#nav-review").hidden = false;
      S.$("#review-start").addEventListener("click", startReview);
      S.onChange(renderStats);
      renderStats();
    },
  };
}());
// Page code, the progress band: export, import and erase, each confirmed inline with neutral verbs. The progress
// file is {learn, review, v}; it is validated whole before anything is replaced.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;
  var FILE_NAME = "patterns-progress.json";

  // `focus` moves focus to the status line: the control that held it is gone after a reset.
  function say(text, focus) {
    var line = S.$("#progress-msg");
    if (!line) return;
    line.textContent = text;
    if (focus) {
      line.setAttribute("tabindex", "-1");
      line.focus();
    }
  }

  function closeConfirm() {
    var box = S.$("#progress-confirm");
    box.hidden = true;
    box.replaceChildren();
  }

  function ask(question, choices) {
    var box = S.$("#progress-confirm");
    var buttons = choices.map(function (c) {
      var b = h("button", { type: "button", text: c.label });
      b.addEventListener("click", function () { closeConfirm(); c.run(); });
      return b;
    });
    var parts = [h("span", { text: question + " " })];
    buttons.forEach(function (b) { parts.push(b, " "); });
    box.replaceChildren.apply(box, parts);
    box.hidden = false;
    buttons[0].focus();
  }

  function exportProgress() {
    var text = Learn.serializeProgress(S.state.review, S.state.learn, Review.serializeState) + "\n";
    var url = URL.createObjectURL(new Blob([text], { type: "application/json" }));
    var link = h("a", { href: url, download: FILE_NAME });
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
    say("Exported " + FILE_NAME + ".");
  }

  function replaceWith(parsed) {
    S.state.review = parsed.review;
    S.state.learn = parsed.learn;
    S.state.notice = "";
    S.state.blocked = [];
    afterSave(S.store.save());
    S.reset();
    say("Progress replaced from the file.", true);
  }

  function importText(text) {
    var parsed;
    try { parsed = Learn.parseProgress(text, Review.parseState); } catch (e) {
      say(e.message + ". Nothing was changed.");
      return;
    }
    ask("Replace progress in this browser with the file?", [
      { label: "Keep", run: function () { say("Kept the progress in this browser."); } },
      { label: "Replace", run: function () { replaceWith(parsed); } },
    ]);
  }

  function importFile(file) {
    var reader = new FileReader();
    reader.onload = function () { importText(String(reader.result)); };
    reader.onerror = function () { say("Could not read that file. Nothing was changed."); };
    reader.readAsText(file);
  }

  function eraseNow() {
    if (!S.store.erase()) {
      say("Erasing failed, so nothing was changed on this page. Try again.", true);
      return;
    }
    S.reset();
    say("Progress erased from this browser.", true);
  }

  function eraseProgress() {
    var n = Learn.answerCount(S.state.review, S.state.learn);
    ask("Erase " + S.plural(n, "answer") + " stored in this browser, and any kept -corrupt copies?", [
      { label: "Keep", run: function () { say("Kept the progress in this browser."); } },
      { label: "Export first", run: exportProgress },
      { label: "Erase", run: eraseNow },
    ]);
  }

  // The first save says where progress is kept and how to erase it.
  function afterSave(first) {
    if (first) {
      say("Saved in this browser under the keys sdp-review and sdp-learn. Erase progress removes them.");
    }
  }

  S.progress = {
    afterSave: afterSave,
    init: function () {
      if (!S.$("#progress")) return;
      S.$("#progress").hidden = false;
      S.$("#nav-progress").hidden = false;
      S.$("#progress-export").addEventListener("click", exportProgress);
      S.$("#progress-erase").addEventListener("click", eraseProgress);
      var picker = S.$("#progress-import");
      picker.addEventListener("change", function () {
        if (picker.files && picker.files[0]) importFile(picker.files[0]);
        picker.value = "";
      });
    },
  };
}());
// Page code, reader levels: the "Show me" control, which layers are open, the run tabs and the copy buttons. The static
// page shows every layer; this only folds and unfolds them, so nothing is ever removed from the page or from search.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;
  var EDGE = 8;

  function currentLevel() { return Learn.levelOf(S.state.learn); }

  function apply() {
    var level = currentLevel();
    var open = Learn.layerState(level);
    document.body.dataset.level = String(level);
    S.$$(".basics-layer").forEach(function (d) { d.open = open.basics; });
    S.$$(".deep-layer").forEach(function (d) { d.open = open.deep; });
    S.$$(".glosses").forEach(function (d) { d.open = open.glosses; });
    S.$$(".cmp-full").forEach(function (d) { d.open = open.compare; });
    S.$$(".cmp-deep").forEach(function (d) { d.open = open.deep; });
    S.$$("#level-control input").forEach(function (r) { r.checked = Number(r.value) === level; });
  }

  function choose(level) {
    var choice = Learn.chooseLevel(S.state.learn, level, S.state.hadStored);
    S.state.learn = choice.learn;
    if (choice.save) S.progress.afterSave(S.store.save());
    apply();
    S.changed();
  }

  function initControl() {
    var control = S.$("#level-control");
    control.hidden = false;
    S.$$("input", control).forEach(function (r) {
      r.addEventListener("change", function () { if (r.checked) choose(Number(r.value)); });
    });
  }

  function closeGlosses(except) {
    S.$$(".gloss[open]").forEach(function (d) { if (d !== except) d.open = false; });
  }

  // A popover opens under its term with left edges aligned, then slides sideways just enough to sit inside the
  // viewport (an 8 px margin), so a term near either edge of a narrow screen never pushes it off the page.
  function place(gloss) {
    var def = S.$(".gloss-def", gloss);
    def.style.left = "";
    var width = document.documentElement.clientWidth;
    var box = def.getBoundingClientRect();
    var wanted = Math.min(Math.max(EDGE, box.left), width - box.width - EDGE);
    def.style.left = (wanted - gloss.getBoundingClientRect().left) + "px";
  }

  // One popover is open at a time. It closes with Escape (focus goes back to its term), on a click elsewhere, and when
  // focus leaves it. The definition takes focus when clicked, so selecting its text does not close it.
  function initPopovers() {
    S.$$(".gloss-def").forEach(function (def) { def.tabIndex = -1; });
    document.addEventListener("toggle", function (event) {
      var gloss = event.target;
      if (!gloss.classList || !gloss.classList.contains("gloss")) return;
      if (gloss.open) { closeGlosses(gloss); place(gloss); } else S.$(".gloss-def", gloss).style.left = "";
    }, true);
    document.addEventListener("click", function (event) {
      if (!event.target.closest(".gloss")) closeGlosses(null);
    });
    document.addEventListener("focusout", function (event) {
      if (!document.hasFocus()) return; // the window lost focus: leave the popover as it is
      var gloss = event.target.closest && event.target.closest(".gloss");
      if (gloss && !(event.relatedTarget && gloss.contains(event.relatedTarget))) gloss.open = false;
    });
    function replace() {
      var open = S.$(".gloss[open]");
      if (open) place(open);
    }
    window.addEventListener("resize", replace);
    window.addEventListener("orientationchange", replace);
    document.addEventListener("keydown", function (event) {
      if (event.key !== "Escape") return;
      var open = event.target.closest && event.target.closest(".gloss[open]");
      if (!open) return;
      open.open = false;
      S.$("summary", open).focus();
    });
  }

  function showPanel(tabs, name) {
    S.$$(".run-panel", tabs).forEach(function (panel) { panel.hidden = panel.dataset.panel !== name; });
    S.$$("[role=tab]", tabs).forEach(function (tab) {
      var on = tab.dataset.panel === name;
      tab.setAttribute("aria-selected", on ? "true" : "false");
      tab.tabIndex = on ? 0 : -1;
    });
  }

  function arrowTarget(tabs, tab, key) {
    var all = S.$$("[role=tab]", tabs);
    var step = key === "ArrowRight" ? 1 : key === "ArrowLeft" ? -1 : 0;
    return step ? all[(all.indexOf(tab) + step + all.length) % all.length] : null;
  }

  function initTabs(tabs) {
    var bar = h("div", { role: "tablist", class: "tab-bar", "aria-label": "Run" });
    S.$$(".run-panel", tabs).forEach(function (panel, i) {
      var heading = S.$(".panel-h", panel);
      var id = "tab-" + tabs.dataset.pattern + "-" + panel.dataset.panel;
      panel.setAttribute("role", "tabpanel");
      panel.setAttribute("aria-labelledby", id);
      var tab = h("button", { type: "button", role: "tab", id: id, class: "tab", "data-panel": panel.dataset.panel, text: heading.textContent });
      tab.addEventListener("click", function () { showPanel(tabs, panel.dataset.panel); });
      tab.addEventListener("keydown", function (event) {
        var next = arrowTarget(tabs, tab, event.key);
        if (!next) return;
        event.preventDefault();
        showPanel(tabs, next.dataset.panel);
        next.focus();
      });
      bar.appendChild(tab);
      heading.hidden = true;
    });
    tabs.insertBefore(bar, tabs.firstChild);
    showPanel(tabs, "recorded");
  }

  function copyText(code, button, say) {
    var text = code.textContent;
    var done = function () { say("Copied."); };
    var fallback = function () {
      var range = document.createRange();
      range.selectNodeContents(code);
      var sel = window.getSelection();
      sel.removeAllRanges();
      sel.addRange(range);
      say("Selected. Press the copy shortcut.");
    };
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(done, fallback);
    else fallback();
  }

  function initCopy(pre) {
    var code = S.$("code", pre);
    var status = h("span", { class: "copy-status", role: "status" });
    var button = h("button", { type: "button", class: "copy", text: "Copy" });
    button.addEventListener("click", function () { copyText(code, button, function (m) { status.textContent = m; }); });
    pre.insertAdjacentElement("afterend", h("p", { class: "copy-row" }, button, " ", status));
  }

  S.levelView = {
    apply: apply,
    init: function () {
      initControl();
      initPopovers();
      S.$$(".run-tabs").forEach(initTabs);
      S.$$("pre.cmd").forEach(initCopy);
      apply();
    },
  };
}());
// Page code, "Try the numbers": swaps the static sweep table of step 4 for a grid the reader marks. The reader ticks the
// cells they expect to be always correct and presses "Check"; each cell then shows its recorded result. Nothing is
// stored. Without scripts the static table stays and shows the same results.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;

  function markBox(id, label) {
    var box = h("input", { type: "checkbox", id: id });
    return { box: box, label: h("label", { for: id, class: "sweep-mark" }, box, " " + label) };
  }

  function buildCell(pid, g, d, a, row) {
    var key = Sweep.cellKey(row.values);
    var mark = markBox("sw-" + pid + "-" + key.split(",").join("-"), g.down + "=" + d + ", " + g.across + "=" + a);
    var result = h("div", { class: "sweep-result", hidden: "" });
    var cell = h("td", { "data-key": key }, mark.label, result);
    return { key: key, row: row, cell: cell, box: mark.box, result: result };
  }

  function buildBody(pid, g) {
    var cells = [];
    var rows = g.downValues.map(function (d, i) {
      var tds = g.acrossValues.map(function (a, j) {
        var built = buildCell(pid, g, d, a, g.cells[i][j]);
        cells.push(built);
        return built.cell;
      });
      return h("tr", {}, h("th", { scope: "row", text: g.down + "=" + d }), tds);
    });
    return { rows: rows, cells: cells };
  }

  function buildTable(pid, g) {
    var head = h("tr", {}, h("th", { scope: "col", text: g.down + " down, " + g.across + " across" }),
      g.acrossValues.map(function (a) { return h("th", { scope: "col", text: g.across + "=" + a }); }));
    var body = buildBody(pid, g);
    var table = h("table", { class: "cmp-table sweep-table" },
      h("thead", {}, head), h("tbody", {}, body.rows));
    return { table: table, cells: body.cells };
  }

  function showResult(built, verdict, total) {
    var row = built.row;
    built.result.hidden = false;
    built.result.textContent = "";
    built.result.appendChild(h("strong", { text: Sweep.cellWord(row) }));
    Sweep.cellFacts(row, total).concat([Sweep.verdictText(verdict)]).forEach(function (line) {
      built.result.appendChild(document.createTextNode(" "));
      built.result.appendChild(h("span", { class: "sweep-line", text: line }));
    });
    built.cell.className = verdict.right ? "right" : "wrong";
  }

  function clearResults(play) {
    play.cells.forEach(function (built) {
      built.result.hidden = true;
      built.cell.className = "";
    });
    play.status.textContent = "";
    play.surprise.textContent = "";
  }

  function check(unit, play) {
    var marked = play.cells.filter(function (c) { return c.box.checked; }).map(function (c) { return c.key; });
    var result = Sweep.score(unit.sweep, marked);
    result.cells.forEach(function (verdict) {
      var built = play.cells.filter(function (c) { return c.key === verdict.key; })[0];
      showResult(built, verdict, unit.sweep.total);
    });
    play.status.textContent = Sweep.scoreLine(result);
    play.surprise.textContent = Sweep.surprises(unit.sweep);
  }

  function mount(root, unit) {
    var g = Sweep.grid(unit.sweep);
    if (!g) return;
    var play = buildTable(unit.id, g);
    play.status = h("p", { class: "sweep-score", role: "status" });
    play.surprise = h("p", { class: "sweep-surprise" });
    var button = h("button", { type: "button", class: "sweep-check", text: "Check" });
    var holder = S.$(".sweep-play", root);
    holder.appendChild(h("p", { class: "sweep-ask", text: "Mark the settings you expect never to return a stale value, then press Check." }));
    holder.appendChild(h("div", { class: "table-scroll", tabindex: "0", role: "region", "aria-label": "Settings to mark" }, play.table));
    holder.appendChild(h("p", { class: "actions" }, button));
    holder.appendChild(play.status);
    holder.appendChild(play.surprise);
    play.cells.forEach(function (c) { c.box.addEventListener("change", function () { clearResults(play); }); });
    button.addEventListener("click", function () { check(unit, play); });
    holder.hidden = false;
    S.$(".sweep-static", root).hidden = true;
  }

  S.sweepView = {
    init: function () {
      S.$$(".unit").forEach(function (unitEl) {
        var root = S.$(".sweep", unitEl);
        var unit = S.unitsById[unitEl.dataset.pattern];
        if (root && unit && unit.sweep) mount(root, unit);
      });
    },
  };
}());
// Page code, the step player under a unit's sequence diagram. The page carries both runs as static SVG and, for readers
// without scripts, an ordered list of sentences. This swaps the list for controls: Prev, Next, First, Last, a "without /
// with" switch that keeps the reader at the same stage, and the sentence of the current step beside its highlighted
// arrow. On a repeat visit the sentence of each later step waits behind "What happens next?" (faded mode). The rules
// live in player.js; nothing here is stored except the unit's "seen" flag.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;
  var LABELS = { without: "Without", with: "With" };

  function buildControls() {
    var c = {
      toggle: Player.SCENARIOS.map(function (name) {
        return h("button", { type: "button", class: "player-scenario " + name, "data-scenario": name, "aria-pressed": "false", text: LABELS[name] });
      }),
      first: h("button", { type: "button", class: "player-first", text: "First" }),
      prev: h("button", { type: "button", class: "player-prev", text: "Prev" }),
      next: h("button", { type: "button", class: "player-next", text: "Next" }),
      last: h("button", { type: "button", class: "player-last", text: "Last" }),
      position: h("span", { class: "player-position" }),
      stage: h("p", { class: "player-stage" }),
      sentence: h("p", { class: "player-sentence" }),
      reveal: h("button", { type: "button", class: "player-reveal", text: "What happens next?" }),
      raw: h("dl", { class: "player-raw-list" }),
    };
    c.now = h("div", { class: "player-now", "aria-live": "polite" }, c.position, c.stage, c.sentence, c.reveal);
    c.root = h("div", { class: "player-panel" },
      h("div", { class: "player-switch", role: "group", "aria-label": "Which run to show" }, c.toggle),
      h("div", { class: "player-buttons" }, c.first, c.prev, c.next, c.last),
      c.now,
      h("details", { class: "trace-raw" }, h("summary", { text: "Recorded fields of this step" }), c.raw));
    return c;
  }

  function showRaw(c, step) {
    c.raw.textContent = "";
    Player.rawFields(step).forEach(function (row) {
      c.raw.appendChild(h("dt", { text: row[0] }));
      c.raw.appendChild(h("dd", { text: row[1] }));
    });
  }

  // Keeps the highlighted arrow inside the diagram's own scroll box, below its sticky lane header: when the arrow is not
  // fully visible with a row of margin, it is centred in the space under the header.
  function keepInView(box, el) {
    var head = S.$(".seq-head", el.closest(".trace-scn"));
    var under = head ? head.getBoundingClientRect().height : 0;
    var rect = el.getBoundingClientRect();
    var top = rect.top - box.getBoundingClientRect().top + box.scrollTop;
    var room = box.clientHeight - under;
    var inside = top >= box.scrollTop + under + rect.height && top + rect.height <= box.scrollTop + box.clientHeight - rect.height;
    if (!inside) box.scrollTop = Math.max(0, top - under - (room - rect.height) / 2);
  }

  function paintDiagram(p) {
    S.$$(".trace-scn", p.root).forEach(function (section) {
      section.hidden = section.dataset.scenario !== p.state.scenario;
    });
    S.$$(".st.cur", p.root).forEach(function (el) { el.classList.remove("cur"); });
    var step = Player.currentStep(p.state, p.traces);
    var el = document.getElementById(p.unit + "-" + p.state.scenario + "-s" + step.n);
    if (!el) return;
    el.classList.add("cur");
    keepInView(el.closest(".seq-box"), el);
  }

  function paint(p) {
    var c = p.controls;
    var step = Player.currentStep(p.state, p.traces);
    var hidden = Player.sentenceHidden(p.faded, p.state, p.revealed);
    c.toggle.forEach(function (b) { b.setAttribute("aria-pressed", String(b.dataset.scenario === p.state.scenario)); });
    // aria-disabled, not disabled: a disabled button that holds focus drops it, and the arrow keys would stop working.
    [c.first, c.prev].forEach(function (b) { b.setAttribute("aria-disabled", String(Player.atFirst(p.state))); });
    [c.last, c.next].forEach(function (b) { b.setAttribute("aria-disabled", String(Player.atLast(p.state, p.traces))); });
    c.position.textContent = Player.positionText(p.state, p.traces);
    c.stage.textContent = "Stage: " + Player.stageLabel(p.state, p.traces);
    c.sentence.textContent = Player.sentence(step, p.traces[p.state.scenario].stages);
    c.sentence.hidden = hidden;
    c.reveal.hidden = !hidden;
    showRaw(c, step);
    paintDiagram(p);
  }

  function used(p) {
    if (Learn.isSeen(S.state.learn, p.unit)) return;
    S.state.learn = Learn.markSeen(S.state.learn, p.unit);
    S.progress.afterSave(S.store.save());
    S.changed();
  }

  function set(p, state) {
    p.state = state;
    used(p);
    paint(p);
  }

  // Arrow keys step the player only while focus is inside it; Home and End jump to the ends.
  function onKey(p, event) {
    var by = { ArrowRight: 1, ArrowLeft: -1 }[event.key];
    if (by !== undefined) set(p, Player.move(p.state, p.traces, by));
    else if (event.key === "Home") set(p, Player.first(p.state));
    else if (event.key === "End") set(p, Player.last(p.state, p.traces));
    else return;
    event.preventDefault();
  }

  function wire(p) {
    var c = p.controls;
    c.toggle.forEach(function (b) {
      b.addEventListener("click", function () { set(p, Player.toggle(p.state, p.traces, b.dataset.scenario)); });
    });
    c.first.addEventListener("click", function () { set(p, Player.first(p.state)); });
    c.prev.addEventListener("click", function () { set(p, Player.move(p.state, p.traces, -1)); });
    c.next.addEventListener("click", function () { set(p, Player.move(p.state, p.traces, 1)); });
    c.last.addEventListener("click", function () { set(p, Player.last(p.state, p.traces)); });
    c.reveal.addEventListener("click", function () {
      p.revealed = Player.stepKey(p.state);
      paint(p);
      c.sentence.focus();
    });
    p.root.addEventListener("keydown", function (event) { onKey(p, event); });
  }

  function mount(root, unit) {
    var controls = buildControls();
    var p = {
      unit: unit.id, root: root, traces: unit.trace, controls: controls, revealed: null,
      state: Player.startState("without"), faded: Learn.isSeen(S.state.learn, unit.id),
    };
    controls.sentence.tabIndex = -1;
    root.appendChild(controls.root);
    root.classList.add("live");
    S.$$(".seq-box", root).forEach(function (box) {
      box.tabIndex = 0;
      box.setAttribute("role", "region");
      box.setAttribute("aria-label", "Sequence diagram, scrolls");
    });
    wire(p);
    paint(p);
    return p;
  }

  var players = [];

  S.playerView = {
    init: function () {
      S.$$(".unit").forEach(function (unitEl) {
        var root = S.$(".trace", unitEl);
        var unit = S.unitsById[unitEl.dataset.pattern];
        if (root && unit && unit.trace) players.push(mount(root, unit));
      });
    },
    // After an erase or an import the seen flags are gone: no player is faded until the stored state says so.
    reset: function () {
      players.forEach(function (p) {
        p.faded = Learn.isSeen(S.state.learn, p.unit);
        p.revealed = null;
        paint(p);
      });
    },
  };
}());
// Page code, the hero's recorded run. The static page holds the diagram of the hero's `without` run cut at the gate (the
// last step before the outcome). Scripts replace it with a player: a copy of the unit's diagram made of only the steps up
// to the gate, which shows one step more every STEP_MS and holds at the gate until the reader predicts. Only then is the
// full diagram (the outcome steps, the final stage's band and label) put in the page; the run plays on to its end and
// the predict view shows the reveal. One control: Play, Pause, Replay (Step under reduced motion, which never autoplays).
// The run pauses off-screen, in a hidden tab, and when keyboard focus enters the controls. The rules live in hero.js.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;
  var hv = null;
  var tabVisible = !document.hidden;

  function stripIds(root) {
    S.$$("[id]", root).forEach(function (el) { el.removeAttribute("id"); });
  }

  // The unit's full `without` lane header and body, copied, or null when the page has none.
  function copyDiagram(unitId) {
    var scn = S.$('#u-' + unitId + ' .trace-scn[data-scenario="without"]');
    var head = scn && S.$(".seq-head", scn);
    var body = scn && S.$(".seq", scn);
    if (!head || !body) return null;
    var pair = { head: head.cloneNode(true), body: body.cloneNode(true) };
    stripIds(pair.head);
    stripIds(pair.body);
    return pair;
  }

  function firstY(el) {
    var own = el.getAttribute("y");
    if (own !== null) return Number(own);
    var span = S.$("tspan", el);
    return span ? Number(span.getAttribute("y")) : -Infinity;
  }

  // A copy of `full` with everything past the gate removed: the steps after it and the shapes, texts and chips that lie
  // below the gate step's row (the final stage's band and label). The view is cut to the same line.
  function cutBody(full, gateStep, gateIndexOfStep) {
    var cut = full.cloneNode(true);
    var row = S.$('.st[data-step="' + gateStep + '"] .hl', cut);
    var line = Number(row.getAttribute("y")) + Number(row.getAttribute("height"));
    S.$$(".st", cut).forEach(function (g) { if (gateIndexOfStep(g.dataset.step) > gateIndexOfStep(gateStep)) g.remove(); });
    S.$$(".band, .chip, .band-label, .at", cut).forEach(function (el) { if (firstY(el) >= line) el.remove(); });
    var box = cut.viewBox.baseVal;
    cut.setAttribute("viewBox", [box.x, box.y, box.width, line - box.y + 2].join(" "));
    return cut;
  }

  function paintDiagram(v) {
    if (v.state.open && v.body !== v.full) {
      v.body.replaceWith(v.full);
      v.body = v.full;
    }
    S.$$(".st", v.body).forEach(function (g) {
      var i = v.stepIndex[g.dataset.step];
      g.classList.toggle("future", i > v.state.index);
      g.classList.toggle("cur", i === v.state.index);
    });
    var cur = S.$(".st.cur", v.body);
    if (cur) keepInView(v.box, cur);
  }

  // Keeps the newest step at the bottom of the diagram's own scroll box; the page itself never scrolls.
  function keepInView(box, el) {
    var rect = el.getBoundingClientRect();
    var top = rect.top - box.getBoundingClientRect().top + box.scrollTop;
    if (top + rect.height * 2 > box.scrollTop + box.clientHeight) box.scrollTop = top + rect.height * 2 - box.clientHeight;
  }

  function paint(v) {
    var step = v.trace.steps[v.state.index];
    v.button.textContent = Hero.controlLabel(v.state, v.reduced);
    v.button.setAttribute("aria-disabled", String(Hero.controlDisabled(v.state, v.reduced)));
    v.position.textContent = Hero.positionText(v.state);
    v.fig.dataset.state = Hero.phase(v.state);
    v.sentence.textContent = Player.sentence(step, v.trace.stages);
    paintDiagram(v);
  }

  function clock(v) {
    var env = { onScreen: v.onScreen, tabVisible: tabVisible };
    var run = Hero.running(v.state, env);
    if (run && v.timer === null) v.timer = window.setInterval(function () { set(v, Hero.tick(v.state)); }, Hero.STEP_MS);
    if (!run && v.timer !== null) { window.clearInterval(v.timer); v.timer = null; }
  }

  // The pending reveal comes once the run is no longer playing on; `byItself` says the run reached its end unaided
  // (only then does the reveal take focus; after a Pause the reader's focus stays where it is).
  function releaseIfDue(v) {
    if (!v.release || !v.state.open || Hero.holdsReveal(v.state)) return;
    var release = v.release;
    v.release = null;
    release(Hero.finished(v.state) && !v.paused);
  }

  function settle(v) {
    paint(v);
    clock(v);
    releaseIfDue(v);
  }

  function set(v, state) {
    v.state = state;
    settle(v);
  }

  // A press, a focus or a motion setting that stops a playing run is not the run ending by itself.
  function byReader(v, state) {
    v.paused = !state.playing;
    set(v, state);
  }

  function teardown() {
    if (!hv) return;
    var v = hv;
    hv = null;
    if (v.timer !== null) window.clearInterval(v.timer);
    if (v.watch) v.watch.disconnect();
    v.motion.removeEventListener("change", v.onMotion);
    if (v.release) { var release = v.release; v.release = null; release(false); }
  }

  function build(v) {
    v.button = h("button", { type: "button", class: "hero-play" });
    v.position = h("span", { class: "hero-position" });
    v.sentence = h("p", { class: "hero-sentence" });
    var controls = h("div", { class: "hero-controls" }, v.button, v.position);
    v.fig.replaceChildren(v.box, controls, v.sentence);
    v.button.addEventListener("click", function () { byReader(v, Hero.press(v.state, v.reduced)); });
    controls.addEventListener("focusin", function (event) {
      if (event.target.matches(":focus-visible")) byReader(v, Hero.pause(v.state));
    });
  }

  function watchScreen(v) {
    v.onScreen = true;
    if (typeof IntersectionObserver !== "function") return;
    v.watch = new IntersectionObserver(function (entries) {
      v.onScreen = entries[entries.length - 1].isIntersecting;
      clock(v);
    });
    v.watch.observe(v.fig);
  }

  // Reduced motion turned on while the page is open: autoplay stops where it is.
  function watchMotion(v) {
    v.motion = window.matchMedia("(prefers-reduced-motion: reduce)");
    v.onMotion = function () {
      v.reduced = v.motion.matches;
      byReader(v, v.reduced ? Hero.pause(v.state) : v.state);
    };
    v.motion.addEventListener("change", v.onMotion);
  }

  function mount() {
    var hero = S.$("#hero");
    var unit = hero && S.unitsById[hero.dataset.pattern];
    var fig = hero && S.$(".hero-run", hero);
    var pair = unit && unit.trace && fig ? copyDiagram(unit.id) : null;
    if (!pair) return null;
    var trace = unit.trace.without;
    var answered = !!S.state.learn.predict[unit.id];
    var stepIndex = {};
    trace.steps.forEach(function (s, i) { stepIndex[s.n] = i; });
    var gateStep = trace.steps[Hero.gateIndex(trace)].n;
    var v = {
      fig: fig, trace: trace, reduced: S.reducedMotion(), release: null, timer: null, watch: null, paused: false,
      stepIndex: stepIndex, full: pair.body, state: null,
    };
    v.state = Hero.start(trace, v.reduced, answered);
    v.body = answered ? pair.body : cutBody(pair.body, gateStep, function (n) { return stepIndex[n]; });
    v.box = h("div", { class: "seq-box hero-box", tabindex: "0", role: "region", "aria-label": "Sequence diagram of the run, scrolls" }, pair.head, v.body);
    build(v);
    watchScreen(v);
    watchMotion(v);
    if (!v.reduced && !answered) v.state = Hero.press(v.state, false);
    settle(v);
    return v;
  }

  document.addEventListener("visibilitychange", function () {
    tabVisible = !document.hidden;
    if (hv) clock(hv);
  });

  S.heroView = {
    // Builds the player for the page's current hero pattern; call again after the hero is rebuilt. A reveal still
    // waiting on the old player is shown first.
    init: function () {
      teardown();
      hv = mount();
    },
    // The reader has predicted: the gate opens. Returns true when the run now plays on and the reveal must wait;
    // `release(byItself)` is called once, when the run has stopped.
    hold: function (release) {
      if (!hv) return false;
      hv.state = Hero.engage(hv.state, hv.reduced);
      hv.paused = false;
      if (!Hero.holdsReveal(hv.state)) { settle(hv); return false; }
      hv.release = release;
      settle(hv);
      return true;
    },
  };
}());
// Page code, boot: loads the stored progress, wires each view, and keeps the marks (lane strips, step rail, card
// text, hero line) in step with it. Without scripts none of this runs and the page still reads in full.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;
  var HELD_BOX = 2;

  function unitKeys(pid) {
    return S.deck.filter(function (q) { return q.unit === pid; }).map(Review.cardKey);
  }

  function paintStrips(pid, unit) {
    var level = Learn.stripLevel(S.state.review, unitKeys(pid));
    var fill = Learn.stripFill(level, unit.lanes.length);
    var label = "Lanes: " + unit.lanes.join(", ") + (level ? ". Memory box " + level + " of 5." : ".");
    S.$$('[data-pattern="' + pid + '"] .strip, [data-id="' + pid + '"] .strip').forEach(function (strip) {
      strip.setAttribute("aria-label", label);
      S.$$(".cell", strip).forEach(function (cell, i) { cell.classList.toggle("on", i < fill); });
    });
  }

  function paintCard(pid, unit) {
    var line = S.$('.card[data-id="' + pid + '"] .card-summary');
    if (!line) return;
    line.textContent = S.state.learn.predict[pid] ? unit.summary : unit.predict.question;
  }

  function paintRail(pid) {
    if (!S.$('.unit[data-pattern="' + pid + '"]')) return;
    var done = Learn.stepsDone(S.state.learn, pid);
    S.$$('.unit[data-pattern="' + pid + '"] .rail a').forEach(function (link) {
      var isDone = done.indexOf(Number(link.dataset.step)) >= 0;
      link.classList.toggle("done", isDone);
      var state = S.$(".rail-state", link);
      if (isDone && !state) link.appendChild(h("span", { class: "rail-state", text: "done" }));
      if (!isDone && state) state.remove();
    });
    var keys = unitKeys(pid);
    var held = keys.filter(function (k) { var c = S.state.review.cards[k]; return c && c.box >= HELD_BOX; }).length;
    S.$('.unit[data-pattern="' + pid + '"] .rail-note').textContent =
      S.state.hadStored ? held + " of " + S.plural(keys.length, "question") + " held 2+ days" : "";
  }

  function paintHero() {
    var status = S.$("#hero-status");
    if (!status) return;
    var started = S.data.units.filter(function (u) { return S.state.learn.predict[u.id]; }).length;
    var n = S.cardsView.counts();
    status.textContent = Learn.readyLine(n.due, n.fresh) + ". " + Predict.startedLine(started, S.data.units.length);
    status.hidden = false;
  }

  function refresh() {
    S.data.units.forEach(function (unit) {
      paintStrips(unit.id, unit);
      paintCard(unit.id, unit);
      paintRail(unit.id);
    });
    paintHero();
    paintChecks();
  }

  // The self-check boxes of step 4 and step 6, by pattern: they follow learn.steps, and erase or import clears them.
  var checks = {};

  function paintChecks() {
    Object.keys(checks).forEach(function (pid) {
      var done = Learn.stepsDone(S.state.learn, pid);
      if (done.indexOf(4) >= 0) checks[pid].compare.checked = true;
      if (done.indexOf(6) >= 0) checks[pid].pitch.forEach(function (b) { b.checked = true; });
    });
  }

  function clearChecks() {
    Object.keys(checks).forEach(function (pid) {
      checks[pid].compare.checked = false;
      checks[pid].pitch.forEach(function (b) { b.checked = false; });
    });
  }

  function initStepChecks() {
    S.$$(".unit").forEach(function (unit) {
      var pid = unit.dataset.pattern;
      var why = S.$(".why-prompt", unit);
      if (why) why.addEventListener("toggle", function () { if (why.open) markStep(pid, 3); });
      var compare = S.$(".step[data-step='4']", unit);
      var box = h("input", { type: "checkbox", id: "cmp-" + pid });
      box.addEventListener("change", function () { if (box.checked) markStep(pid, 4); });
      compare.appendChild(h("p", { class: "self-check" }, box, " ", h("label", { for: "cmp-" + pid, text: "I can say when to use it and when not to." })));
      checks[pid] = { compare: box, pitch: initPitch(unit, pid) };
    });
  }

  function initPitch(unit, pid) {
    var step = S.$(".step[data-step='6']", unit);
    var data = S.unitsById[pid];
    var old = S.$(".pitch-prompt", step);
    var details = S.$(".rubric-details", step);
    var block = Explain.pitchBlock(h, data.pitch, "rb-" + pid);
    old.replaceWith(block);
    details.remove();
    var boxes = S.$$("input[type=checkbox]", block);
    boxes.forEach(function (b) {
      b.addEventListener("change", function () {
        if (boxes.every(function (x) { return x.checked; })) markStep(pid, 6);
      });
    });
    return boxes;
  }

  function markStep(pid, n) {
    S.state.learn = Learn.markStep(S.state.learn, pid, n);
    S.progress.afterSave(S.store.save());
    S.changed();
  }

  function initSearch() {
    var box = S.$("#search");
    var input = S.$("#search-q");
    if (!box || !input) return;
    box.hidden = false;
    input.addEventListener("input", function () {
      var ids = Search.rank(input.value, S.data.units);
      S.$$("#cards li").forEach(function (li) {
        li.hidden = ids.indexOf(S.$(".card", li).dataset.id) < 0;
      });
      var top = ids.length ? S.unitsById[ids[0]].title : "";
      S.$("#search-status").textContent = Search.statusText(ids.length, S.data.units.length, top);
      var planned = S.$("#search-planned");
      var titles = input.value.trim() ? Search.rank(input.value, S.data.planned).map(function (id) {
        return S.data.planned.filter(function (u) { return u.id === id; })[0].title;
      }) : [];
      planned.textContent = Search.plannedLine(titles);
      planned.hidden = titles.length === 0;
    });
  }

  // On a phone the menu and the long comparison details start folded; the HTML keeps them open for readers without scripts.
  function collapseOnPhones() {
    if (!window.matchMedia || !window.matchMedia("(max-width: 759px)").matches) return;
    S.$$("details.menu, details.cmp-full, details.cmp-method, details.sweep-explain").forEach(function (d) { d.open = false; });
  }

  S.store.load();
  S.predictView.init();
  S.heroView.init();
  S.cardsView.init();
  S.progress.init();
  S.levelView.init();
  S.sweepView.init();
  S.playerView.init();
  initStepChecks();
  initSearch();
  collapseOnPhones();
  // After an erase or an import: views are rebuilt from the new state.
  S.reset = function () {
    S.predictView.init({ rebuild: true });
    S.heroView.init();
    clearChecks();
    S.playerView.reset();
    S.levelView.apply();
    S.changed();
  };
  S.onChange(refresh);
  refresh();
}());
