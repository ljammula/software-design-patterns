// Page code, the progress band: export, import and erase, each confirmed inline with neutral verbs. The progress
// file is {learn, review, v}; it is validated whole before anything is replaced.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;
  var FILE_NAME = "patterns-progress.json";

  // `focus` moves focus to the status line: the control that held it is gone after a reset.
  function say(text, focus) {
    var line = S.$("#progress-msg");
    if (!line) return;
    line.textContent = text;
    if (focus) {
      line.setAttribute("tabindex", "-1");
      line.focus();
    }
  }

  function closeConfirm() {
    var box = S.$("#progress-confirm");
    box.hidden = true;
    box.replaceChildren();
  }

  function ask(question, choices) {
    var box = S.$("#progress-confirm");
    var buttons = choices.map(function (c) {
      var b = h("button", { type: "button", text: c.label });
      b.addEventListener("click", function () { closeConfirm(); c.run(); });
      return b;
    });
    var parts = [h("span", { text: question + " " })];
    buttons.forEach(function (b) { parts.push(b, " "); });
    box.replaceChildren.apply(box, parts);
    box.hidden = false;
    buttons[0].focus();
  }

  function exportProgress() {
    var text = Learn.serializeProgress(S.state.review, S.state.learn, Review.serializeState) + "\n";
    var url = URL.createObjectURL(new Blob([text], { type: "application/json" }));
    var link = h("a", { href: url, download: FILE_NAME });
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
    say("Exported " + FILE_NAME + ".");
  }

  function replaceWith(parsed) {
    S.state.review = parsed.review;
    S.state.learn = parsed.learn;
    S.state.notice = "";
    S.state.blocked = [];
    afterSave(S.store.save());
    S.reset();
    say("Progress replaced from the file.", true);
  }

  function importText(text) {
    var parsed;
    try { parsed = Learn.parseProgress(text, Review.parseState); } catch (e) {
      say(e.message + ". Nothing was changed.");
      return;
    }
    ask("Replace progress in this browser with the file?", [
      { label: "Keep", run: function () { say("Kept the progress in this browser."); } },
      { label: "Replace", run: function () { replaceWith(parsed); } },
    ]);
  }

  function importFile(file) {
    var reader = new FileReader();
    reader.onload = function () { importText(String(reader.result)); };
    reader.onerror = function () { say("Could not read that file. Nothing was changed."); };
    reader.readAsText(file);
  }

  function eraseNow() {
    if (!S.store.erase()) {
      say("Erasing failed, so nothing was changed on this page. Try again.", true);
      return;
    }
    S.reset();
    say("Progress erased from this browser.", true);
  }

  function eraseProgress() {
    var n = Learn.answerCount(S.state.review, S.state.learn);
    ask("Erase " + S.plural(n, "answer") + " stored in this browser, and any kept -corrupt copies?", [
      { label: "Keep", run: function () { say("Kept the progress in this browser."); } },
      { label: "Export first", run: exportProgress },
      { label: "Erase", run: eraseNow },
    ]);
  }

  // The first save says where progress is kept and how to erase it.
  function afterSave(first) {
    if (first) {
      say("Saved in this browser under the keys sdp-review and sdp-learn. Erase progress removes them.");
    }
  }

  S.progress = {
    afterSave: afterSave,
    init: function () {
      if (!S.$("#progress")) return;
      S.$("#progress").hidden = false;
      S.$("#nav-progress").hidden = false;
      S.$("#progress-export").addEventListener("click", exportProgress);
      S.$("#progress-erase").addEventListener("click", eraseProgress);
      var picker = S.$("#progress-import");
      picker.addEventListener("change", function () {
        if (picker.files && picker.files[0]) importFile(picker.files[0]);
        picker.value = "";
      });
    },
  };
}());
