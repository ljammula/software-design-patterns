// Page code, reader levels: the "Show me" control, which layers are open, the run tabs and the copy buttons. The static
// page shows every layer; this only folds and unfolds them, so nothing is ever removed from the page or from search.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;
  var EDGE = 8;

  function currentLevel() { return Learn.levelOf(S.state.learn); }

  function apply() {
    var level = currentLevel();
    var open = Learn.layerState(level);
    document.body.dataset.level = String(level);
    S.$$(".basics-layer").forEach(function (d) { d.open = open.basics; });
    S.$$(".deep-layer").forEach(function (d) { d.open = open.deep; });
    S.$$(".glosses").forEach(function (d) { d.open = open.glosses; });
    S.$$(".cmp-full").forEach(function (d) { d.open = open.compare; });
    S.$$(".cmp-deep").forEach(function (d) { d.open = open.deep; });
    S.$$("#level-control input").forEach(function (r) { r.checked = Number(r.value) === level; });
  }

  function choose(level) {
    var choice = Learn.chooseLevel(S.state.learn, level, S.state.hadStored);
    S.state.learn = choice.learn;
    if (choice.save) S.progress.afterSave(S.store.save());
    apply();
    S.changed();
  }

  function initControl() {
    var control = S.$("#level-control");
    if (!control) return;
    control.hidden = false;
    S.$$("input", control).forEach(function (r) {
      r.addEventListener("change", function () { if (r.checked) choose(Number(r.value)); });
    });
  }

  function closeGlosses(except) {
    S.$$(".gloss[open]").forEach(function (d) { if (d !== except) d.open = false; });
  }

  // A popover opens under its term with left edges aligned, then slides sideways just enough to sit inside the
  // viewport (an 8 px margin), so a term near either edge of a narrow screen never pushes it off the page.
  function place(gloss) {
    var def = S.$(".gloss-def", gloss);
    def.style.left = "";
    var width = document.documentElement.clientWidth;
    var box = def.getBoundingClientRect();
    var wanted = Math.min(Math.max(EDGE, box.left), width - box.width - EDGE);
    def.style.left = (wanted - gloss.getBoundingClientRect().left) + "px";
  }

  // One popover is open at a time. It closes with Escape (focus goes back to its term), on a click elsewhere, and when
  // focus leaves it. The definition takes focus when clicked, so selecting its text does not close it.
  function initPopovers() {
    S.$$(".gloss-def").forEach(function (def) { def.tabIndex = -1; });
    document.addEventListener("toggle", function (event) {
      var gloss = event.target;
      if (!gloss.classList || !gloss.classList.contains("gloss")) return;
      if (gloss.open) { closeGlosses(gloss); place(gloss); } else S.$(".gloss-def", gloss).style.left = "";
    }, true);
    document.addEventListener("click", function (event) {
      if (!event.target.closest(".gloss")) closeGlosses(null);
    });
    document.addEventListener("focusout", function (event) {
      if (!document.hasFocus()) return; // the window lost focus: leave the popover as it is
      var gloss = event.target.closest && event.target.closest(".gloss");
      if (gloss && !(event.relatedTarget && gloss.contains(event.relatedTarget))) gloss.open = false;
    });
    function replace() {
      var open = S.$(".gloss[open]");
      if (open) place(open);
    }
    window.addEventListener("resize", replace);
    window.addEventListener("orientationchange", replace);
    document.addEventListener("keydown", function (event) {
      if (event.key !== "Escape") return;
      var open = event.target.closest && event.target.closest(".gloss[open]");
      if (!open) return;
      open.open = false;
      S.$("summary", open).focus();
    });
  }

  function showPanel(tabs, name) {
    S.$$(".run-panel", tabs).forEach(function (panel) { panel.hidden = panel.dataset.panel !== name; });
    S.$$("[role=tab]", tabs).forEach(function (tab) {
      var on = tab.dataset.panel === name;
      tab.setAttribute("aria-selected", on ? "true" : "false");
      tab.tabIndex = on ? 0 : -1;
    });
  }

  function arrowTarget(tabs, tab, key) {
    var all = S.$$("[role=tab]", tabs);
    var step = key === "ArrowRight" ? 1 : key === "ArrowLeft" ? -1 : 0;
    return step ? all[(all.indexOf(tab) + step + all.length) % all.length] : null;
  }

  function initTabs(tabs) {
    var bar = h("div", { role: "tablist", class: "tab-bar", "aria-label": "Run" });
    S.$$(".run-panel", tabs).forEach(function (panel, i) {
      var heading = S.$(".panel-h", panel);
      var id = "tab-" + tabs.dataset.pattern + "-" + panel.dataset.panel;
      panel.setAttribute("role", "tabpanel");
      panel.setAttribute("aria-labelledby", id);
      var tab = h("button", { type: "button", role: "tab", id: id, class: "tab", "data-panel": panel.dataset.panel, text: heading.textContent });
      tab.addEventListener("click", function () { showPanel(tabs, panel.dataset.panel); });
      tab.addEventListener("keydown", function (event) {
        var next = arrowTarget(tabs, tab, event.key);
        if (!next) return;
        event.preventDefault();
        showPanel(tabs, next.dataset.panel);
        next.focus();
      });
      bar.appendChild(tab);
      heading.hidden = true;
    });
    tabs.insertBefore(bar, tabs.firstChild);
    showPanel(tabs, "recorded");
  }

  function copyText(code, button, say) {
    var text = code.textContent;
    var done = function () { say("Copied."); };
    var fallback = function () {
      var range = document.createRange();
      range.selectNodeContents(code);
      var sel = window.getSelection();
      sel.removeAllRanges();
      sel.addRange(range);
      say("Selected. Press the copy shortcut.");
    };
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(done, fallback);
    else fallback();
  }

  function initCopy(pre) {
    var code = S.$("code", pre);
    var status = h("span", { class: "copy-status", role: "status" });
    var button = h("button", { type: "button", class: "copy", text: "Copy" });
    button.addEventListener("click", function () { copyText(code, button, function (m) { status.textContent = m; }); });
    pre.insertAdjacentElement("afterend", h("p", { class: "copy-row" }, button, " ", status));
  }

  S.levelView = {
    apply: apply,
    init: function () {
      initControl();
      initPopovers();
      S.$$(".run-tabs").forEach(initTabs);
      S.$$("pre.cmd").forEach(initCopy);
      apply();
    },
  };
}());
