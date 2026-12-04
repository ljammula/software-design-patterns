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
