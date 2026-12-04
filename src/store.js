// Page code, the browser's storage. Two keys, written only after the first answer. The rules (a corrupt value is
// copied to a free "-corrupt" name and never erased, a copy that cannot be written blocks saving over that key) are
// in persist.js, which node tests with a fake storage; this file only connects it to localStorage and the page state.
(function () {
  "use strict";
  var S = window.SDP;
  var SAVE_ERROR = "Progress could not be saved:";

  function storage() {
    try { return window.localStorage; } catch (e) {
      var down = function () { throw new Error("storage unavailable"); };
      return { getItem: down, setItem: down, removeItem: down, key: down, length: 0 };
    }
  }

  var codecs = {
    review: { parse: function (text) { return Learn.parseReviewSafe(text, Review.parseState); }, empty: Review.emptyState() },
    learn: { parse: Learn.parseLearn, empty: Learn.emptyLearn() },
  };

  function load() {
    var out = Persist.load(storage(), codecs);
    S.state.review = out.values.review;
    S.state.learn = out.values.learn;
    S.state.canSave = out.canSave;
    S.state.hadStored = out.hadStored;
    S.state.blocked = out.blocked;
    S.state.notice = out.notice;
  }

  // Returns true when this call wrote the first stored value.
  function save() {
    if (!S.state.canSave) return false;
    var result = Persist.save(storage(), S.state.blocked, [
      { key: Persist.KEYS.learn, serialize: Learn.serializeLearn, value: S.state.learn },
      { key: Persist.KEYS.review, serialize: Review.serializeState, value: S.state.review },
    ]);
    if (!result.saved) {
      if (result.message) {
        S.state.canSave = result.canSave;
        S.state.notice = result.message;
      }
      return false;
    }
    if (S.state.notice.indexOf(SAVE_ERROR) === 0) S.state.notice = "";
    var first = !S.state.hadStored;
    S.state.hadStored = true;
    return first;
  }

  // Removes both keys and the kept copies; the page starts empty and the notice is cleared. When a removal fails the
  // state is left as it was and false is returned.
  function erase() {
    if (!Persist.erase(storage())) return false;
    S.state.review = Review.emptyState();
    S.state.learn = Learn.emptyLearn();
    S.state.hadStored = false;
    S.state.blocked = [];
    S.state.notice = "";
    return true;
  }

  S.store = { load: load, save: save, erase: erase };
}());
