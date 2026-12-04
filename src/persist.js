// Pure storage logic for the two progress keys: no DOM, no global. The caller passes the storage object (the
// browser's localStorage, or a fake in tests) and the parse and serialize functions. Works as an ES module under
// node; build.py turns it into a classic script (window.Persist).

export const KEYS = { review: "sdp-review", learn: "sdp-learn" };
export const UNAVAILABLE = "Progress can't be saved in this browser; export it before leaving.";

function read(storage, key) {
  try {
    return { ok: true, raw: storage.getItem(key) };
  } catch (e) {
    return { ok: false, raw: null };
  }
}

// Copies an unreadable value to the first free "<key>-corrupt" or "<key>-corrupt-<n>" name, never overwriting a
// copy; a copy that already holds the same value is reused, so reloading does not pile up copies. Returns the name
// the value is kept under, or null when no copy could be written.
export function keepCorrupt(storage, key, raw) {
  try {
    let name = key + "-corrupt";
    for (let n = 1; ; n++) {
      const have = storage.getItem(name);
      if (have === null) break;
      if (have === raw) return name;
      name = key + "-corrupt-" + n;
    }
    storage.setItem(name, raw);
    return name;
  } catch (e) {
    return null;
  }
}

function describeProblems(kept, lost) {
  const notes = [];
  if (kept.length) {
    const where = kept.map((k) => k.key + " (kept as " + k.name + ")").join(", ");
    notes.push("Saved progress could not be read: " + where + ". This page started empty.");
  }
  if (lost.length) {
    notes.push("Saved progress could not be read (" + lost.join(", ") + ") and could not be copied first. " +
      "Progress will not be saved over it in this session; export it before leaving.");
  }
  return notes.join(" ");
}

// codecs: {review: {parse, empty}, learn: {parse, empty}}. Returns
// {values, hadStored, canSave, blocked (keys never to be written this session), notice}.
export function load(storage, codecs) {
  const out = { values: {}, hadStored: false, canSave: true, blocked: [], notice: "" };
  const kept = [];
  const lost = [];
  for (const part of ["review", "learn"]) {
    const key = KEYS[part];
    const got = read(storage, key);
    out.values[part] = codecs[part].empty;
    if (!got.ok) {
      out.canSave = false;
      continue;
    }
    if (got.raw === null) continue;
    out.hadStored = true;
    try {
      out.values[part] = codecs[part].parse(got.raw);
    } catch (e) {
      const name = keepCorrupt(storage, key, got.raw);
      if (name) kept.push({ key, name });
      else {
        lost.push(key);
        out.blocked.push(key);
      }
    }
  }
  out.notice = (out.canSave ? [] : [UNAVAILABLE]).concat(describeProblems(kept, lost)).filter(Boolean).join(" ");
  return out;
}

// entries: [{key, serialize, value}] in write order. Every value is serialized before anything is written, so a
// serialization error writes nothing and leaves saving enabled. A blocked key is never written.
// Returns {saved, canSave, message}; `skipped` is set when no key was written because every key is blocked.
export function save(storage, blocked, entries) {
  let texts;
  try {
    texts = entries.map((e) => e.serialize(e.value));
  } catch (e) {
    return { saved: false, canSave: true, message: "Progress could not be saved: " + e.message };
  }
  const toWrite = entries.map((e, i) => ({ key: e.key, text: texts[i] })).filter((e) => !blocked.includes(e.key));
  if (toWrite.length === 0) return { saved: false, skipped: true, canSave: true, message: "" };
  try {
    toWrite.forEach((e) => storage.setItem(e.key, e.text));
  } catch (e) {
    return { saved: false, canSave: false, message: UNAVAILABLE };
  }
  return { saved: true, canSave: true, message: "" };
}

function ownedKey(name) {
  return Object.values(KEYS).some((key) => name === key || name.startsWith(key + "-corrupt"));
}

// Removes both keys and every kept "-corrupt" copy; nothing else in the storage is touched. Every removal is tried;
// returns true only when all of them (and the listing) succeeded.
export function erase(storage) {
  let names;
  try {
    names = [];
    for (let i = 0; i < storage.length; i++) names.push(storage.key(i));
  } catch (e) {
    return false;
  }
  let ok = true;
  names.filter((name) => name !== null && ownedKey(name)).forEach((name) => {
    try {
      storage.removeItem(name);
    } catch (e) {
      ok = false;
    }
  });
  return ok;
}
