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
