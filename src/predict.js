// Pure prediction logic: no DOM, no clock, no storage. Works as an ES module under node;
// build.py turns it into a classic script (window.Predict) for file:// pages.

// predict: {question, options:[{text, correct, why}]}; index: the option the reader picked.
export function gradePrediction(predict, index) {
  const correctIndex = predict.options.findIndex((o) => o.correct);
  return { correct: index === correctIndex, correctIndex };
}

// The last non-empty line of a recorded block, trimmed: the line that states the outcome.
export function outcomeLine(block) {
  const lines = block.split("\n").map((l) => l.trim()).filter(Boolean);
  return lines.length ? lines[lines.length - 1] : "";
}

// The words after a reveal, shared by the page and the live region: what was predicted, what the run recorded,
// and one plain verdict word.
export function feedback(predict, index, withoutBlock) {
  const correct = gradePrediction(predict, index).correct;
  return {
    predicted: "You predicted: " + predict.options[index].text + ".",
    recorded: "The recorded run: " + outcomeLine(withoutBlock) + ".",
    verdict: correct ? "Right" : "Not this time",
    correct,
  };
}

// The sentence the live region announces after a reveal.
export function announcement(predict, index, withoutBlock) {
  const f = feedback(predict, index, withoutBlock);
  return f.predicted + " " + f.recorded + " " + f.verdict + ".";
}

// A hero pattern's recorded `without` run should have at least this many steps to be worth playing; a run with fewer
// than MIN_PLAYABLE_STEPS cannot be played at all (a gate needs a step before it).
export const HERO_MIN_STEPS = 6;
export const MIN_PLAYABLE_STEPS = 2;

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
export function heroChoice(unitIds, answered, dueUnitId, stepCounts) {
  if (unitIds.length === 0) return null;
  const open = unitIds.filter((id) => !answered[id]);
  if (open.length > 0) return playable(open, stepCounts);
  if (dueUnitId && unitIds.includes(dueUnitId)) return dueUnitId;
  return playable(unitIds, stepCounts);
}

// The second half of the hero line.
export function startedLine(started, total) {
  return started + " of " + total + (total === 1 ? " pattern" : " patterns") + " started.";
}

// The whole hero for one pattern, built from that pattern's own data with the caller's element factory
// `h(tag, attrs, ...children)`: its lane strip, setup, question, options host, recorded run (both arms, conclusion,
// command, why prompt), live region and links. Nothing is carried over from another pattern's hero.
export function heroBlock(h, unit) {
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
