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
