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
