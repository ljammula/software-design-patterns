// Pure quiz logic: no DOM, no clock. Works as an ES module under node;
// build.py turns it into a classic script (window.Quiz) for file:// pages.

export function mulberry32(seed) {
  let a = seed >>> 0;
  return function next() {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

export function shuffle(items, seed) {
  const out = items.slice();
  const rand = mulberry32(seed);
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(rand() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

// Every unit check, every choosing scenario, then every concept check, then every note check, in data order.
export function buildDeck(bundle) {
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

export function filterDeck(deck, pathId) {
  if (!pathId || pathId === "all") return deck.slice();
  return deck.filter((q) => q.path === pathId);
}

// A copy of the question with its options shuffled (the data lists the right answer first).
export function prepareQuestion(q, seed) {
  return { ...q, options: shuffle(q.options, seed) };
}

export function buildSession(bundle, pathId, seed) {
  const deck = shuffle(filterDeck(buildDeck(bundle), pathId), seed);
  return deck.map((q, i) => prepareQuestion(q, seed + i + 1));
}

export function grade(question, optionIndex) {
  const correctIndex = question.options.findIndex((o) => o.correct);
  return { correct: optionIndex === correctIndex, correctIndex };
}

// results: [{id, correct}]
export function score(results) {
  const correct = results.filter((r) => r.correct).length;
  const total = results.length;
  return {
    correct,
    total,
    percent: total === 0 ? 0 : Math.round((100 * correct) / total),
    missed: results.filter((r) => !r.correct).map((r) => r.id),
  };
}
