// Page code, boot: loads the stored progress, wires each view, and keeps the marks (lane strips, step rail, card
// text) in step with it. Without scripts none of this runs and the page still reads in full.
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

  function refresh() {
    S.data.units.forEach(function (unit) {
      paintStrips(unit.id, unit);
      paintCard(unit.id, unit);
      paintRail(unit.id);
    });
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
      // Each card's list item, not the lane cells inside the card: those are list items too.
      S.$$("#cards .card").forEach(function (card) {
        card.parentElement.hidden = ids.indexOf(card.dataset.id) < 0;
      });
      S.$$("#cards .path-group").forEach(function (group) {
        group.hidden = S.$$(".card", group).every(function (card) { return card.parentElement.hidden; });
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

  // A link shared before the index became a catalogue ("#u-<id>" or "#u-<id>-s<n>") opens that pattern's page.
  function redirectOldLink() {
    var m = /^#u-([a-z0-9_]+)(-s[0-9]+)?$/.exec(location.hash);
    if (!m || !S.$("#map") || !S.unitsById[m[1]]) return false;
    location.replace("p/" + m[1] + ".html" + (m[2] ? location.hash : ""));
    return true;
  }

  if (redirectOldLink()) return;
  S.store.load();
  S.predictView.init();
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
    S.predictView.init();
    clearChecks();
    S.playerView.reset();
    S.levelView.apply();
    S.changed();
  };
  S.onChange(refresh);
  refresh();
}());
