// Pure logic of the hero's playback: which step of the recorded run is shown, when it holds, and what the one control
// does. No DOM, no clock, no storage; the view owns the timer and feeds `tick` every STEP_MS. Works as an ES module under
// node; build.py turns it into a classic script (window.Hero) for file:// pages.
//
// A trace is the page's {steps, stages}. The gate is the last step before the final stage, the stage that holds the
// outcome: the run plays up to it, then holds until `engage` (the reader has predicted). The state is
// {index, gate, last, open, playing}: `index` counts from 0 over the steps, `open` is true once the gate is passed.

export const STEP_MS = 700;

// The index of the step the run holds at: the one just before the first step of the final stage. A run with one stage
// (or a final stage the trace window cut off) holds one step short of the end.
export function gateIndex(trace) {
  const steps = trace.steps;
  const final = trace.stages[trace.stages.length - 1];
  const at = trace.stages.length > 1 ? steps.findIndex((s) => s.n === final.first) : -1;
  const gate = at > 0 ? at - 1 : steps.length - 2;
  return Math.max(0, Math.min(gate, steps.length - 1));
}

// `reduced` (prefers-reduced-motion) never plays by itself: it starts on the gate step. `answered` (the reader already
// predicted here) starts on the last step with the gate open.
export function start(trace, reduced, answered) {
  const gate = gateIndex(trace);
  const last = trace.steps.length - 1;
  if (answered) return { index: last, gate, last, open: true, playing: false };
  return { index: reduced ? gate : 0, gate, last, open: false, playing: false };
}

// The last index the run may reach now.
export function limit(state) {
  return state.open ? state.last : state.gate;
}

export function atLimit(state) {
  return state.index >= limit(state);
}

// One step further when playing; it stops playing on arriving at the limit.
export function tick(state) {
  if (!state.playing) return state;
  if (atLimit(state)) return { ...state, playing: false };
  const index = state.index + 1;
  return { ...state, index, playing: index < limit(state) };
}

// One step by hand (the reduced-motion control); never past the limit.
export function stepOnce(state) {
  return atLimit(state) ? state : { ...state, index: state.index + 1, playing: false };
}

// The reader has predicted: the gate opens and the run goes on to its end (by hand when `reduced`).
export function engage(state, reduced) {
  const open = { ...state, open: true };
  return { ...open, playing: !reduced && open.index < open.last };
}

// What the single control does: reduced steps; a playing run pauses; a run at its limit starts over; otherwise it plays.
export function press(state, reduced) {
  if (reduced) return stepOnce(state);
  if (state.playing) return { ...state, playing: false };
  if (atLimit(state)) return { ...state, index: 0, playing: true };
  return { ...state, playing: true };
}

export function controlLabel(state, reduced) {
  if (reduced) return "Step";
  if (state.playing) return "Pause";
  return atLimit(state) ? "Replay" : "Play";
}

// The control does nothing (shown as unavailable) when the reduced-motion stepping has reached its limit.
export function controlDisabled(state, reduced) {
  return reduced && atLimit(state);
}

// True once the run has reached its end after the gate opened: the reveal may show.
export function finished(state) {
  return state.open && state.index >= state.last;
}

// The reader moved keyboard focus into the controls: a playing run stops where it is.
export function pause(state) {
  return state.playing ? { ...state, playing: false } : state;
}

// The clock runs only while the run is playing, on screen and in a visible tab.
export function running(state, env) {
  return state.playing && env.onScreen && env.tabVisible;
}

// The reveal waits only while the run plays on after the gate has opened; in any other state it may show.
export function holdsReveal(state) {
  return state.open && state.playing;
}

// Where the run is, for the page and its checks: "playing", "gate" (held, waiting for the prediction), "done" or "paused".
export function phase(state) {
  if (finished(state)) return "done";
  if (state.playing) return "playing";
  return !state.open && state.index >= state.gate ? "gate" : "paused";
}

// "Step 3 of 44" for the shown step.
export function positionText(state) {
  return "Step " + (state.index + 1) + " of " + (state.last + 1);
}
