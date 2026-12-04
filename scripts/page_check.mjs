// Opens a built page from file:// in headless Chrome and fails on script errors, console errors,
// network requests or a missing disclaimer. Needs Chrome; not part of `make verify`.
import { spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { pathToFileURL } from "node:url";

const CHROME = process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const DISCLAIMER = "Independent of the authors and O'Reilly";
const SETTLE_MS = 500;
const ANIMATION_SETTLE_MS = 1400;
const LOAD_TIMEOUT_MS = 15000;
const STEP_TIMEOUT_MS = 10000;
const WAIT_MS = 20000;
const POLL_MS = 100;
const SIGNAL_CODES = { SIGINT: 130, SIGTERM: 143 };
const LOCAL_SCHEMES = ["file:", "data:", "about:"];

function freePort() {
  return new Promise((ok, fail) => {
    const server = createServer();
    server.once("error", fail);
    server.listen(0, "127.0.0.1", () => {
      const { port } = server.address();
      server.close(() => ok(port));
    });
  });
}

const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms));

// Settles like `promise`, or rejects with `message` after `ms`.
function within(promise, ms, message) {
  let timer;
  const limit = new Promise((_, fail) => {
    timer = setTimeout(() => fail(new Error(message)), ms);
  });
  return Promise.race([promise, limit]).finally(() => clearTimeout(timer));
}

function opened(ws, what) {
  const open = new Promise((ok, fail) => {
    ws.addEventListener("open", ok);
    ws.addEventListener("error", () => fail(new Error(`cannot connect to ${what}`)));
  });
  return within(open, STEP_TIMEOUT_MS, `no connection to ${what} in ${STEP_TIMEOUT_MS / 1000} s`);
}

async function fetchJson(url, tries = 100) {
  for (let i = 0; i < tries; i++) {
    try {
      const res = await fetch(url);
      if (res.ok) return await res.json();
    } catch {
      // Chrome is still starting
    }
    await sleep(100);
  }
  throw new Error(`no answer from ${url}`);
}

class Session {
  constructor(ws) {
    this.ws = ws;
    this.next = 1;
    this.waiting = new Map();
    this.listeners = [];
    ws.addEventListener("message", (e) => this.onMessage(JSON.parse(e.data)));
    ws.addEventListener("close", () => this.rejectAll(new Error("browser connection closed")));
  }

  rejectAll(error) {
    this.waiting.forEach(({ fail }) => fail(error));
    this.waiting.clear();
  }

  onMessage(msg) {
    if (msg.id && this.waiting.has(msg.id)) {
      const { ok, fail } = this.waiting.get(msg.id);
      this.waiting.delete(msg.id);
      if (msg.error) fail(new Error(`${msg.error.message} (${msg.error.code})`));
      else ok(msg);
    } else if (msg.method) {
      this.listeners.forEach((fn) => fn(msg));
    }
  }

  send(method, params = {}) {
    const id = this.next++;
    const reply = new Promise((ok, fail) => {
      this.waiting.set(id, { ok, fail });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
    return within(reply, STEP_TIMEOUT_MS, `${method} got no reply in ${STEP_TIMEOUT_MS / 1000} s`)
      .catch((e) => {
        this.waiting.delete(id);
        throw e;
      });
  }

  on(fn) {
    this.listeners.push(fn);
  }
}

function judge(problems) {
  return (msg) => {
    const p = msg.params;
    if (msg.method === "Runtime.exceptionThrown") {
      problems.push(`exception: ${p.exceptionDetails.exception?.description || p.exceptionDetails.text}`);
    } else if (msg.method === "Runtime.consoleAPICalled" && p.type === "error") {
      problems.push(`console error: ${p.args.map((a) => a.value ?? a.description).join(" ")}`);
    } else if (msg.method === "Log.entryAdded" && p.entry.level === "error") {
      problems.push(`log error: ${p.entry.text} ${p.entry.url || ""}`.trim());
    } else if (msg.method === "Network.requestWillBeSent") {
      if (!LOCAL_SCHEMES.some((s) => p.request.url.startsWith(s))) problems.push(`network request: ${p.request.url}`);
    }
  };
}

async function loadPage(session, url) {
  const loaded = new Promise((ok) => session.on((m) => m.method === "Page.loadEventFired" && ok()));
  await Promise.all(["Runtime", "Log", "Network", "Page"].map((d) => session.send(`${d}.enable`)));
  const nav = await session.send("Page.navigate", { url });
  if (nav.result?.errorText) throw new Error(`cannot open ${url}: ${nav.result.errorText}`);
  await within(loaded, LOAD_TIMEOUT_MS, `page did not finish loading in ${LOAD_TIMEOUT_MS / 1000} s: ${url}`);
  await sleep(SETTLE_MS);
}

async function disclaimerProblems(session) {
  const expr = `(document.getElementById("disclaimer") || {}).textContent || ""`;
  const res = await session.send("Runtime.evaluate", { expression: expr, returnByValue: true });
  const text = String(res.result?.result?.value ?? "").replace(/\s+/g, " ").replace(/’/g, "'");
  return text.includes(DISCLAIMER) ? [] : [`no #disclaimer element containing "${DISCLAIMER}"`];
}

const USAGE = `usage: node scripts/page_check.mjs <page.html> [flags]
  --reduced-motion    emulate prefers-reduced-motion: reduce, and fail if an animation is still running at the end
  --no-js             disable scripts
  --steps <file.json> run a list of {click: css} / {expectText: {selector, includes}} / {expectHidden: css} actions in order
                      (also {expectTextMatches: {selector, regex}}, {expectTextNotMatches: {selector, regex}}, {waitVisible: css}, {waitHidden: css}, {reload: true}, {goto: "<path relative to the current page's file>"} (same tab, waits for load), {screenshot: path, clip: css (optional)}, {focus: css}, {key: "Enter"|" "|"Escape"}, {type: {selector, text}} (sets the value, fires input),
                      {expectFocusWithin: css}, {expectFocusNotWithin: css}, {expectStorage: {key, includes}}, {expectOpen: css},
                      {expectClosed: css}, {expectChecked: css} and {expectWithinViewport: css}, {expectMaxHeight: {selector, px}} and {resize: px}) after load
  --screenshot <path> write a PNG of the page after the steps
  --width <px>        viewport width (default 1280)
  --dark              emulate prefers-color-scheme: dark`;

function parseArgs(argv) {
  const opts = { page: null, reducedMotion: false, noJs: false, steps: null, screenshot: null, width: 1280, dark: false };
  const takesValue = { "--steps": "steps", "--screenshot": "screenshot", "--width": "width" };
  const switches = { "--reduced-motion": "reducedMotion", "--no-js": "noJs", "--dark": "dark" };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a in switches) opts[switches[a]] = true;
    else if (a in takesValue) opts[takesValue[a]] = argv[++i];
    else if (a.startsWith("--")) throw new Error(`unknown flag ${a}`);
    else opts.page = a;
  }
  opts.width = Number(opts.width);
  if (!Number.isInteger(opts.width) || opts.width < 200) throw new Error("--width needs a number of pixels");
  return opts;
}

async function evaluate(session, expression) {
  const res = await session.send("Runtime.evaluate", { expression, returnByValue: true });
  const out = res.result;
  if (out.exceptionDetails) throw new Error(`page script failed: ${out.exceptionDetails.text}`);
  return out.result.value;
}

// Polls (up to WAIT_MS) until the element exists and is visible (`visible` true) or exists and is hidden (false).
async function waitFor(session, selector, visible) {
  const expr = `(function(){var e=document.querySelector(${q(selector)});if(!e)return null;return !e.closest("[hidden]")&&getComputedStyle(e).display!=="none";})()`;
  for (let waited = 0; waited <= WAIT_MS; waited += POLL_MS) {
    if ((await evaluate(session, expr)) === visible) return true;
    await sleep(POLL_MS);
  }
  return false;
}

// expectTextMatches / expectTextNotMatches {selector, regex}: the element's text, spaces collapsed, must (not) match.
async function textMatchProblems(session, step) {
  const name = step.expectTextMatches ? "expectTextMatches" : "expectTextNotMatches";
  const { selector, regex } = step[name];
  let re;
  try {
    re = new RegExp(regex);
  } catch (e) {
    return [`step ${name}: bad regex /${regex}/ for ${selector}: ${e.message}`];
  }
  const raw = await evaluate(session, `(function(){var e=document.querySelector(${q(selector)});return e?e.textContent:null;})()`);
  if (raw === null) return [`step ${name}: no element matches ${selector}`];
  const text = raw.replace(/\s+/g, " ").trim();
  if (step.expectTextMatches) return re.test(text) ? [] : [`step ${name}: ${selector} does not match /${regex}/ (text: ${q(text.slice(0, 100))})`];
  const hit = re.exec(text);
  return hit ? [`step ${name}: ${selector} matches /${regex}/ (near: ${q(text.slice(Math.max(0, hit.index - 40), hit.index + 60))})`] : [];
}

async function emulate(session, opts) {
  const features = [{ name: "prefers-color-scheme", value: opts.dark ? "dark" : "light" }];
  if (opts.reducedMotion) features.push({ name: "prefers-reduced-motion", value: "reduce" });
  await session.send("Emulation.setEmulatedMedia", { features });
  await session.send("Emulation.setDeviceMetricsOverride", { width: opts.width, height: 900, deviceScaleFactor: 1, mobile: opts.width < 600 });
  if (opts.noJs) await session.send("Emulation.setScriptExecutionDisabled", { value: true });
}

const q = (value) => JSON.stringify(value);
let runOptions = {};
let currentUrl = null; // the file URL the tab shows now: `goto` changes it, `reload` reopens it

async function runStep(session, step, url) {
  if (step.click) {
    const found = await evaluate(session, `(function(){var e=document.querySelector(${q(step.click)});if(!e)return false;e.click();return true;})()`);
    await sleep(150);
    return found ? [] : [`step click: no element matches ${step.click}`];
  }
  if (step.expectText) {
    const { selector, includes } = step.expectText;
    const text = await evaluate(session, `(function(){var e=document.querySelector(${q(selector)});return e?e.textContent:null;})()`);
    if (text === null) return [`step expectText: no element matches ${selector}`];
    return text.replace(/\s+/g, " ").includes(includes) ? [] : [`step expectText: ${selector} does not contain ${q(includes)}`];
  }
  if (step.expectTextMatches || step.expectTextNotMatches) return textMatchProblems(session, step);
  if (step.waitVisible) {
    return (await waitFor(session, step.waitVisible, true)) ? [] : [`step waitVisible: ${step.waitVisible} did not appear`];
  }
  if (step.waitHidden) {
    return (await waitFor(session, step.waitHidden, false)) ? [] : [`step waitHidden: ${step.waitHidden} is absent or still visible`];
  }
  if (step.expectHidden) {
    const hidden = await evaluate(session, `(function(){var e=document.querySelector(${q(step.expectHidden)});return !e||!!e.closest("[hidden]")||getComputedStyle(e).display==="none";})()`);
    return hidden ? [] : [`step expectHidden: ${step.expectHidden} is visible`];
  }
  if (step.expectOpen || step.expectClosed) {
    const selector = step.expectOpen || step.expectClosed;
    const open = await evaluate(session, `(function(){var e=document.querySelector(${q(selector)});return e?!!e.open:null;})()`);
    if (open === null) return [`step ${step.expectOpen ? "expectOpen" : "expectClosed"}: no element matches ${selector}`];
    return open === !!step.expectOpen ? [] : [`step ${step.expectOpen ? "expectOpen" : "expectClosed"}: ${selector} is ${open ? "open" : "closed"}`];
  }
  if (step.resize) {
    await emulate(session, { ...runOptions, width: step.resize });
    await sleep(300);
    return [];
  }
  if (step.expectWithinViewport) {
    const box = await evaluate(session, `(function(){var e=document.querySelector(${q(step.expectWithinViewport)});if(!e)return null;var r=e.getBoundingClientRect();return [r.left,r.right,document.documentElement.clientWidth];})()`);
    if (box === null) return [`step expectWithinViewport: no element matches ${step.expectWithinViewport}`];
    const [left, right, width] = box;
    return left >= 0 && right <= width ? [] : [`step expectWithinViewport: ${step.expectWithinViewport} spans ${Math.round(left)} to ${Math.round(right)} in a ${width} px viewport`];
  }
  if (step.expectMaxHeight) {
    const { selector, px } = step.expectMaxHeight;
    const height = await evaluate(session, `(function(){var e=document.querySelector(${q(selector)});return e?e.getBoundingClientRect().height:null;})()`);
    if (height === null) return [`step expectMaxHeight: no element matches ${selector}`];
    return height <= px ? [] : [`step expectMaxHeight: ${selector} is ${Math.round(height)} px tall, over ${px} px`];
  }
  if (step.expectChecked) {
    const checked = await evaluate(session, `(function(){var e=document.querySelector(${q(step.expectChecked)});return e?!!e.checked:null;})()`);
    return checked === true ? [] : [`step expectChecked: ${step.expectChecked} is not checked`];
  }
  if (step.focus) {
    const found = await evaluate(session, `(function(){var e=document.querySelector(${q(step.focus)});if(!e)return false;e.focus();return document.activeElement===e;})()`);
    return found ? [] : [`step focus: cannot focus ${step.focus}`];
  }
  if (step.key) {
    await pressKey(session, step.key);
    await sleep(150);
    return [];
  }
  if (step.type) {
    const { selector, text } = step.type;
    const found = await evaluate(session, `(function(){var e=document.querySelector(${q(selector)});if(!e)return false;e.focus();e.value=${q(text)};e.dispatchEvent(new Event("input",{bubbles:true}));return true;})()`);
    await sleep(150);
    return found ? [] : [`step type: no element matches ${selector}`];
  }
  if (step.expectFocusWithin) {
    const inside = await evaluate(session, `(function(){var e=document.querySelector(${q(step.expectFocusWithin)});return !!e&&e.contains(document.activeElement);})()`);
    return inside ? [] : [`step expectFocusWithin: focus is not inside ${step.expectFocusWithin}`];
  }
  if (step.expectFocusNotWithin) {
    const inside = await evaluate(session, `(function(){var e=document.querySelector(${q(step.expectFocusNotWithin)});return !!e&&e.contains(document.activeElement);})()`);
    return inside ? [`step expectFocusNotWithin: focus is inside ${step.expectFocusNotWithin}`] : [];
  }
  if (step.expectStorage) {
    const { key, includes } = step.expectStorage;
    const value = await evaluate(session, `localStorage.getItem(${q(key)})`);
    return String(value).includes(includes) ? [] : [`step expectStorage: ${key} does not contain ${q(includes)}`];
  }
  if (step.reload) {
    await loadPage(session, currentUrl);
    return [];
  }
  if (step.goto) {
    currentUrl = new URL(step.goto, currentUrl).href;
    await loadPage(session, currentUrl);
    return [];
  }
  if (step.screenshot) {
    try {
      await screenshot(session, step.screenshot, step.clip);
    } catch (e) {
      return [`step screenshot: ${e.message}`];
    }
    return [];
  }
  return [`step: unknown action ${q(step)}`];
}

const KEYS = { Home: { key: "Home", code: "Home", windowsVirtualKeyCode: 36 }, End: { key: "End", code: "End", windowsVirtualKeyCode: 35 }, ArrowRight: { key: "ArrowRight", code: "ArrowRight", windowsVirtualKeyCode: 39 }, ArrowLeft: { key: "ArrowLeft", code: "ArrowLeft", windowsVirtualKeyCode: 37 }, Escape: { key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 }, Enter: { key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, text: "\r" }, " ": { key: " ", code: "Space", windowsVirtualKeyCode: 32, text: " " } };

async function pressKey(session, name) {
  const k = KEYS[name];
  if (!k) throw new Error(`step key: unsupported key ${q(name)}`);
  await session.send("Input.dispatchKeyEvent", { type: "keyDown", ...k });
  await session.send("Input.dispatchKeyEvent", { type: "keyUp", key: k.key, code: k.code, windowsVirtualKeyCode: k.windowsVirtualKeyCode });
}

async function runSteps(session, file, url) {
  const steps = JSON.parse(readFileSync(file, "utf8"));
  const problems = [];
  for (const step of steps) problems.push(...(await runStep(session, step, url)));
  return problems;
}

// `clip` (a CSS selector, optional) limits the picture to that element; a selector that matches nothing fails the step.
const SIZE_LIMIT = /too large|texture|maximum.*size|size limit/i;

function clipRect(session, selector) {
  return evaluate(session, `(function(){var e=document.querySelector(${q(selector)});if(!e)return null;var b=e.getBoundingClientRect();return [b.left+scrollX,b.top+scrollY,b.width,b.height];})()`);
}

function clipParams(r) {
  return { x: r[0], y: r[1], width: r[2], height: r[3], scale: 1 };
}

async function screenshot(session, path, clip) {
  await sleep(ANIMATION_SETTLE_MS);
  const params = { format: "png", captureBeyondViewport: true };
  if (clip) {
    const r = await clipRect(session, clip);
    if (!r) throw new Error(`no element matches clip ${clip}`);
    params.clip = clipParams(r);
  }
  let shot;
  try {
    shot = await session.send("Page.captureScreenshot", params);
  } catch (e) {
    if (!SIZE_LIMIT.test(String(e && e.message))) throw e;
    console.warn(`screenshot ${path}: page over the browser size limit, capturing the viewport only`);
    const retry = { format: "png", captureBeyondViewport: false };
    if (clip) {
      await evaluate(session, `(function(){var e=document.querySelector(${q(clip)});if(e)e.scrollIntoView({block:"start"});return true;})()`);
      const r = await clipRect(session, clip);
      if (!r) throw new Error(`no element matches clip ${clip}`);
      retry.clip = clipParams(r);
    }
    shot = await session.send("Page.captureScreenshot", retry);
  }
  mkdirSync(dirname(resolve(path)), { recursive: true });
  writeFileSync(resolve(path), Buffer.from(shot.result.data, "base64"));
}

async function motionProblems(session) {
  const running = await evaluate(session, "document.getAnimations().length");
  return running === 0 ? [] : [`reduced motion: ${running} animation(s) still running`];
}

async function check(target, port, opts) {
  const version = await fetchJson(`http://127.0.0.1:${port}/json/version`);
  const browser = new Session(new WebSocket(version.webSocketDebuggerUrl));
  await opened(browser.ws, "the browser");
  const { result } = await browser.send("Target.createTarget", { url: "about:blank" });
  const targets = await fetchJson(`http://127.0.0.1:${port}/json/list`);
  const tab = targets.find((t) => t.id === result.targetId);
  const session = new Session(new WebSocket(tab.webSocketDebuggerUrl));
  await opened(session.ws, "the page");
  const problems = [];
  session.on(judge(problems));
  const url = pathToFileURL(target).href;
  runOptions = opts;
  currentUrl = url;
  await emulate(session, opts);
  await loadPage(session, url);
  problems.push(...(await disclaimerProblems(session)));
  if (opts.steps) problems.push(...(await runSteps(session, opts.steps, url)));
  if (opts.reducedMotion && !opts.noJs) problems.push(...(await motionProblems(session)));
  if (opts.screenshot) await screenshot(session, opts.screenshot);
  session.ws.close();
  browser.ws.close();
  return problems;
}

function startChrome(port, profile) {
  const chrome = spawn(
    CHROME,
    ["--headless=new", `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`,
      "--disable-background-networking", "--no-first-run", "about:blank"],
    { stdio: "ignore" },
  );
  const died = new Promise((_, fail) => {
    chrome.on("error", (e) => fail(new Error(`cannot start Chrome (${CHROME}): ${e.message}`)));
    chrome.on("exit", (code, signal) => fail(new Error(`Chrome exited early (${signal || `code ${code}`})`)));
  });
  died.catch(() => {});
  return { chrome, died };
}

// Kill Chrome (this run's PID only), wait for it to exit so it stops writing, then remove its profile.
async function cleanup(chrome, profile) {
  if (chrome.exitCode === null && chrome.signalCode === null) {
    const gone = new Promise((ok) => chrome.once("exit", ok));
    chrome.kill();
    await Promise.race([gone, sleep(5000)]);
  }
  rmSync(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 });
}

// Runs the check; a signal only aborts it (the first one counts), and the finally block cleans up.
async function main() {
  let opts;
  try {
    opts = parseArgs(process.argv.slice(2));
  } catch (e) {
    console.error(`${e.message}\n${USAGE}`);
    return 2;
  }
  const arg = opts.page;
  if (!arg) {
    console.error(USAGE);
    return 2;
  }
  const target = resolve(arg);
  const port = await freePort();
  const profile = mkdtempSync(join(tmpdir(), "page-check-"));
  const { chrome, died } = startChrome(port, profile);
  let signal = null;
  let abort;
  const aborted = new Promise((_, fail) => {
    abort = fail;
  });
  aborted.catch(() => {});
  for (const name of Object.keys(SIGNAL_CODES)) {
    process.on(name, () => {
      if (signal) return;
      signal = name;
      abort(new Error(`interrupted by ${name}`));
    });
  }
  let code = 1;
  try {
    const problems = await Promise.race([check(target, port, opts), died, aborted]);
    problems.forEach((p) => console.log(p));
    if (problems.length === 0) console.log(`page check ok: ${arg}`);
    code = problems.length ? 1 : 0;
  } catch (err) {
    if (!signal) console.error(`page check failed: ${err.message}`);
    code = signal ? SIGNAL_CODES[signal] : 1;
  } finally {
    chrome.removeAllListeners("exit");
    await cleanup(chrome, profile);
  }
  return code;
}

main().then((code) => process.exit(code), (err) => {
  console.error(`page check failed: ${err.message}`);
  process.exit(1);
});
