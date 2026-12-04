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

  // A unit link ("#u-<id>-s<n>") lives on that pattern's page; a note link stays on this one.
  function pagePath(href) {
    return href.replace(/^#u-([a-z0-9_]+)-s[0-9]+$/, "p/$1.html$&");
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
      found.map(function (l) { return h("a", { href: pagePath(l.href), text: l.text }); }));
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
