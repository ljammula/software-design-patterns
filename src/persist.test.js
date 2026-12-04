import { test } from "node:test";
import assert from "node:assert/strict";
import { load, save, erase, keepCorrupt, UNAVAILABLE } from "./persist.js";

class FakeStorage {
  constructor(data = {}, failWrite = () => false, failRead = false, failRemove = () => false) {
    this.data = new Map(Object.entries(data));
    this.failWrite = failWrite;
    this.failRead = failRead;
    this.failRemove = failRemove;
  }
  get length() { return this.data.size; }
  key(i) { return [...this.data.keys()][i] ?? null; }
  getItem(k) {
    if (typeof this.failRead === "function" ? this.failRead(k) : this.failRead) throw new Error("SecurityError");
    return this.data.has(k) ? this.data.get(k) : null;
  }
  setItem(k, v) {
    if (this.failWrite(k)) throw new Error("QuotaExceededError");
    this.data.set(k, String(v));
  }
  removeItem(k) {
    if (this.failRemove(k)) throw new Error("SecurityError");
    this.data.delete(k);
  }
}

const parse = (text) => {
  const v = JSON.parse(text);
  if (v.v !== 1) throw new Error("bad");
  return v;
};
const codecs = { review: { parse, empty: { v: 1, cards: {} } }, learn: { parse, empty: { v: 1, predict: {} } } };
const good = JSON.stringify({ v: 1 });

test("empty storage loads empty values and says nothing", () => {
  const out = load(new FakeStorage(), codecs);
  assert.equal(out.hadStored, false);
  assert.equal(out.canSave, true);
  assert.equal(out.notice, "");
  assert.deepEqual(out.blocked, []);
});

test("unreadable storage cannot save and says so", () => {
  const out = load(new FakeStorage({}, () => false, true), codecs);
  assert.equal(out.canSave, false);
  assert.equal(out.notice, UNAVAILABLE);
});

test("a corrupt value is reported as kept only after the copy is written", () => {
  const s = new FakeStorage({ "sdp-review": "{oops" });
  const out = load(s, codecs);
  assert.equal(s.getItem("sdp-review-corrupt"), "{oops");
  assert.match(out.notice, /kept as sdp-review-corrupt/);
  assert.deepEqual(out.blocked, []);
  assert.equal(out.canSave, true);
});

test("an existing -corrupt copy is never overwritten: the next free number is used", () => {
  const s = new FakeStorage({ "sdp-review": "{new bad", "sdp-review-corrupt": "OLD", "sdp-review-corrupt-1": "OLDER" });
  const out = load(s, codecs);
  assert.equal(s.getItem("sdp-review-corrupt"), "OLD");
  assert.equal(s.getItem("sdp-review-corrupt-1"), "OLDER");
  assert.equal(s.getItem("sdp-review-corrupt-2"), "{new bad");
  assert.match(out.notice, /sdp-review-corrupt-2/);
});

test("when the copy cannot be written the key is blocked, and the notice does not claim it was kept", () => {
  const s = new FakeStorage({ "sdp-review": "{oops" }, (k) => k.includes("-corrupt"));
  const out = load(s, codecs);
  assert.deepEqual(out.blocked, ["sdp-review"]);
  assert.doesNotMatch(out.notice, /kept as/);
  assert.match(out.notice, /could not be copied/);
  assert.match(out.notice, /not be saved/);
  s.failWrite = () => false;
  const result = save(s, out.blocked, [{ key: "sdp-review", serialize: JSON.stringify, value: { v: 1 } }]);
  assert.equal(result.saved, false);
  assert.equal(result.skipped, true);
  assert.equal(s.getItem("sdp-review"), "{oops", "a blocked key is never written");
});

test("keepCorrupt returns the name it wrote, or null", () => {
  assert.equal(keepCorrupt(new FakeStorage(), "sdp-learn", "x"), "sdp-learn-corrupt");
  assert.equal(keepCorrupt(new FakeStorage({}, () => true), "sdp-learn", "x"), null);
});

test("save serializes both values first: a serialization error writes nothing and keeps saving enabled", () => {
  const s = new FakeStorage();
  const boom = () => { throw new Error("cannot serialize learn"); };
  const result = save(s, [], [
    { key: "sdp-learn", serialize: boom, value: {} },
    { key: "sdp-review", serialize: JSON.stringify, value: { v: 1 } },
  ]);
  assert.equal(result.saved, false);
  assert.equal(result.canSave, true);
  assert.match(result.message, /cannot serialize learn/);
  assert.equal(s.length, 0);
});

test("save writes learn, then review", () => {
  const order = [];
  const s = new FakeStorage();
  const original = s.setItem.bind(s);
  s.setItem = (k, v) => { order.push(k); original(k, v); };
  save(s, [], [
    { key: "sdp-learn", serialize: JSON.stringify, value: { v: 1 } },
    { key: "sdp-review", serialize: JSON.stringify, value: { v: 1 } },
  ]);
  assert.deepEqual(order, ["sdp-learn", "sdp-review"]);
});

test("a quota error on write disables saving and says so", () => {
  const result = save(new FakeStorage({}, () => true), [], [{ key: "sdp-learn", serialize: JSON.stringify, value: { v: 1 } }]);
  assert.equal(result.saved, false);
  assert.equal(result.canSave, false);
  assert.equal(result.message, UNAVAILABLE);
});

test("erase removes both keys and every kept -corrupt copy, and nothing else", () => {
  const s = new FakeStorage({
    "sdp-review": good, "sdp-learn": good, "sdp-review-corrupt": "x", "sdp-review-corrupt-3": "x",
    "sdp-learn-corrupt": "x", "other": "keep",
  });
  assert.equal(erase(s), true);
  assert.deepEqual([...s.data.keys()], ["other"]);
});

test("the same corrupt value loaded five times leaves one copy", () => {
  const s = new FakeStorage({ "sdp-review": "{oops" });
  for (let i = 0; i < 5; i++) load(s, codecs);
  assert.deepEqual([...s.data.keys()].sort(), ["sdp-review", "sdp-review-corrupt"]);
});

test("an existing copy with the same value is reused, a different value gets the next free name", () => {
  const s = new FakeStorage({ "sdp-learn-corrupt": "A", "sdp-learn-corrupt-1": "B" });
  assert.equal(keepCorrupt(s, "sdp-learn", "B"), "sdp-learn-corrupt-1");
  assert.equal(keepCorrupt(s, "sdp-learn", "C"), "sdp-learn-corrupt-2");
  assert.equal(s.length, 3 + 0);
});

test("save reports skipped, not saved, when no key was written", () => {
  const s = new FakeStorage();
  const entry = (key) => ({ key, serialize: JSON.stringify, value: { v: 1 } });
  const none = save(s, ["sdp-learn", "sdp-review"], [entry("sdp-learn"), entry("sdp-review")]);
  assert.deepEqual(none, { saved: false, skipped: true, canSave: true, message: "" });
  assert.equal(s.length, 0);
  assert.equal(save(s, [], []).saved, false);
  const some = save(s, ["sdp-review"], [entry("sdp-learn"), entry("sdp-review")]);
  assert.equal(some.saved, true);
  assert.deepEqual([...s.data.keys()], ["sdp-learn"]);
});

test("an unreadable key and a corrupt key are both reported", () => {
  const s = new FakeStorage({ "sdp-learn": "{x" }, () => false, (k) => k === "sdp-review");
  const out = load(s, codecs);
  assert.equal(out.canSave, false);
  assert.ok(out.notice.startsWith(UNAVAILABLE));
  assert.match(out.notice, /sdp-learn \(kept as sdp-learn-corrupt\)/);
});

test("erase reports failure when a removal throws, and still removes what it can", () => {
  const s = new FakeStorage({ "sdp-review": good, "sdp-learn": good, "sdp-learn-corrupt": "x" }, () => false, false,
    (k) => k === "sdp-review");
  assert.equal(erase(s), false);
  assert.deepEqual([...s.data.keys()], ["sdp-review"]);
});

test("erase reports failure when the storage cannot be listed", () => {
  const s = new FakeStorage();
  s.key = () => { throw new Error("SecurityError"); };
  s.data.set("sdp-review", good);
  assert.equal(erase(s), false);
});
