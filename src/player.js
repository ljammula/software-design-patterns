// Pure logic of the step player under a unit's sequence diagram: which step is current, moving within bounds, switching
// between the "without" and "with" runs while staying at the same stage, and the faded mode that hides the next
// sentence on a repeat visit. No DOM, no clock, no storage. Works as an ES module under node; build.py turns it into a
// classic script (window.Player) for file:// pages.
//
// A trace is {steps, stages}: a step has {n, at, lane, kind, name, text, stage, to?, input?} and `stage` is an index
// into `stages`, each {tag, label, first, last}. The state is {scenario, index} with `index` counting from 0.

export const SCENARIOS = ["without", "with"];

export function startState(scenario) {
  return { scenario: SCENARIOS.includes(scenario) ? scenario : SCENARIOS[0], index: 0 };
}

function stepsOf(state, traces) {
  return traces[state.scenario].steps;
}

function clamp(index, length) {
  return Math.max(0, Math.min(length - 1, index));
}

// Moves by `delta` steps and stops at the first and the last step.
export function move(state, traces, delta) {
  return { ...state, index: clamp(state.index + delta, stepsOf(state, traces).length) };
}

export function first(state) {
  return { ...state, index: 0 };
}

export function last(state, traces) {
  return { ...state, index: stepsOf(state, traces).length - 1 };
}

export function atFirst(state) {
  return state.index === 0;
}

export function atLast(state, traces) {
  return state.index === stepsOf(state, traces).length - 1;
}

export function currentStep(state, traces) {
  return stepsOf(state, traces)[state.index];
}

export function positionText(state, traces) {
  return "Step " + (state.index + 1) + " of " + stepsOf(state, traces).length;
}

export function stageLabel(state, traces) {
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
export function sameStageIndex(from, index, to) {
  const at = from.steps[index].stage;
  const stage = matchingStage(from.stages, at, to.stages);
  if (stage < 0) return 0;
  const found = to.steps.findIndex((s) => s.n === to.stages[stage].first);
  return found < 0 ? 0 : found;
}

// Switches to the other run (or to `scenario`) and lands on the first step of the same stage.
export function toggle(state, traces, scenario) {
  const target = scenario || SCENARIOS[(SCENARIOS.indexOf(state.scenario) + 1) % SCENARIOS.length];
  if (target === state.scenario || !traces[target]) return state;
  return { scenario: target, index: sameStageIndex(traces[state.scenario], state.index, traces[target]) };
}

// The key naming the step whose sentence the reader asked to see; null until they ask.
export function stepKey(state) {
  return state.scenario + ":" + state.index;
}

// Faded mode hides the sentence of every step after the first until the reader asks for that one. `revealed` is the
// stepKey they asked for, or null.
export function sentenceHidden(faded, state, revealed) {
  return faded && state.index > 0 && revealed !== stepKey(state);
}

// The raw recorded fields of a step, for the Deep level: [[label, value]].
export function rawFields(step) {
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
export function messageWords(detail) {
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
export function sentence(step, stages) {
  const labels = {};
  for (const s of stages) labels[s.tag] = s.label;
  const [kind, detail] = nameParts(step.name);
  let text = sentenceBody(kind, detail, step, labels);
  if (!/[.!?]$/.test(text) && !(kind === "mark" && !step.note)) text += ".";
  if (step.note === "window start") return text + " The recording starts here.";
  return step.note ? text + " Note: " + step.note + "." : text;
}
