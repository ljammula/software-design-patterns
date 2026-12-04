# AGENTS.md

| Rule | Detail |
|---|---|
| Tooling | Python 3.12 (stdlib only) for checks; Go 1.26 (stdlib only) for code; Node (no packages) for the site's pure-logic tests and the page check |
| Step files | `scripts/checks/*.json` hold no number that changes when a pattern is added (pattern counts, `N cards ready`, which pattern is first or the start pattern): match them with `expectTextMatches` regexes and keep exact assertions on a fixed pattern such as `quorum_reads_writes` |
| Merge gate | `make verify` (set `REQUIRE_DENY=1` to make a missing deny list a failure) |
| Visibility | The repo will be public: nothing private in any file; the leak check scans the whole tree |
| Book | No book text; the format lint and the owner's review guard this |
| Design | `plans/plan.md`; the site's learning experience `plans/ux.md` |

## Rules

- `chapter_checked` and `owner_read` are the owner's, or the main session's when the owner delegates them explicitly (recorded in the stamp's `by`, e.g. `main session (owner-delegated <date>)`); the standing delegation for `reviewed` alone does not cover them.
- Rebuild (`make build`) and commit `docs/` after any content change (pattern JSON, `src/`, `build.py`); the `site` check fails on a stale `docs/`.
- Mutation probes run on a copy of the tree or with `PYTHONDONTWRITEBYTECODE=1` (a stale `.pyc` once failed a clean tree).
- A change to an example or the harness that changes a results file goes through `make compare`, and one that changes a trace file (any edit to a pattern's non-test `.go` files changes `example_sha256`) through `make trace`, in the same PR.
- Edit a script only when no run of it is in progress.
- Kill only your own processes, by PID.
- A harness change that alters any recorded file goes through `make regen` in its own PR.
- Write explanations and code from the pattern's cited primary sources (`origin`, `references`), never with the book open; reuse none of the book's wording, figures, examples or illustrative scenarios.
- The book's title appears only inside a citation (a reference field or a citation line such as the README's Book table); no cover art, animal image or publisher logo.
- README keeps a line starting "Independent of the authors and O'Reilly"; every generated page under `docs/` carries it in a visible element with `id="disclaimer"` (`checks/disclaimer.py`).
- A pattern whose `origin.year` is under 20 years before release goes on the owner's patent-review list in the notes repo.

## Layout

| Path | Purpose |
|---|---|
| `go.mod` | Module `github.com/ljammula/software-design-patterns`, go 1.26, no requires |
| `Makefile` | `make verify`; `make compare` writes every `patterns/<id>/results.json`; `make trace` writes every `patterns/<id>/trace-<scenario>.json`; `make build` writes `docs/` and removes files under it that the build does not produce (`IGNORED_NAMES` in `build.py`, `.DS_Store`, are left alone); `make page-check` opens `docs/index.html` (catalogue, review, progress, coverage, notes, old-link redirect) and the `docs/p/` pages (the lesson, the level picker, the player, previous and next links) in headless Chrome (needs Chrome, not part of verify) |
| `notes.py`, `render_notes.py`, `notes/` | `notes/<id>.md` (front matter `title`, `date`, `related` pattern ids, repeatable `ref: <title> \| <https url>`, repeatable `unverified: <ref title>`; then plain-text paragraphs and `- ` lists) and optional `notes/<id>.checks.json` (quiz cards that join the review deck as `note:<id>:<i>`); `render_notes` draws the Notes band, newest date first, with `[unverified]` beside each marked source; delete an `unverified:` line once the source is checked |
| `overlap.py` | `make overlap BOOK_TEXT=<path outside the repo>`: normalises both texts, finds any shared 8-word run in all repo prose (pattern.json strings, `glossary.json`, notes, README, AGENTS, Go comments and string literals under `patterns/` and `sim/`, visible text of `docs/**/*.html`), prints only `file:line hash`, exit 1 on any; with `STAMP=1 SOURCE=<label>` a clean run writes `overlap_checked {date, hash, source}` into every pattern |
| `readme_table.py` | `make readme` writes the patterns table between the marker lines of `README.md` from the results files; the `readme` check fails when it is stale |
| `new_pattern.py`, `templates/pattern/` | `make new P=<id>`: copies the skeleton (`.go.tmpl` files, so Go never compiles the folder) to `patterns/<id>/` with the catalogue row's title, path, level and origin, and flips the planned row to written; the skeleton fails verify until filled and reviewed |
| `verify.py` | Runs each check in `checks/`, prints one line per check |
| `checks/` | One check per file: `leak`, `format_lint`, `disclaimer`, `patterns`, `catalogue`, `notes`, `readme`, `stamps`, `examples`, `comparisons`, `traces`, `site`, `complexity`, `go`; `tree.py` lists and reads files behind a `Tree` interface (git listing, else walk; a git failure fails the check); `runner.py` is the subprocess interface; a check raises `Skip` when it cannot run |
| `cmd/simlint/` | Go lint: determinism rules for `sim/` and `patterns/` (import allowlist, no concurrency, no floats by type or literal, no map `range`), complexity for every package |
| `sim/` | Deterministic simulation harness (stdlib only, virtual integer ms): `World` with one `(at, seq)` event queue, named random streams (`rng.go` only), `Log`, `Metrics`, nodes, `Send`, `After`, faults, `Disk` with unsynced writes; `testdata/` pins two scenario logs (`go test ./sim -update` rewrites them) |
| `patterns/<id>/` | One pattern: `pattern.json`, `example.go` (declares the interfaces it needs, `Run` wires a `sim` world), `main.go` (`patterncli.Main`), `example_test.go`; with a comparison also `compare.go`, `compare_test.go`, `results.json` (written by `make compare`); every pattern also has `trace.go` (`Traces()`: the example's `without` and `with` runs) and `trace-without.json`, `trace-with.json` (written by `make trace`); `example.trace_filter` (event kinds kept) and `example.trace_window` (`[from, to]` ms; the trace header repeats it and the stage in progress at the window start is kept) in `pattern.json` are optional and keep a trace within its caps |
| `sim/patterncli/` | The shared command line of every pattern's `main.go`: no argument prints the example; `compare` prints the pattern's `Comparison()` report as JSON (exit 2 when it has none); `trace <scenario>` prints that run's trace JSON (exit 2 for a pattern without `Traces()` or an unknown scenario); any other argument is an unknown command (exit 2) |
| `sim/compare/` | The comparison framework: `Spec` (kind `safety` or `cost`, cases, `Run`, `Claim`), `Validate`, `Results`, and the integer-only JSON `Report` with per-arm, fault and no-fault summaries |
| `sim/trace/` | The trace recorder: `Build` turns a run's event log into the trace JSON (integers only; steps from send, deliver, drop, fault, crash, restart, disk, result and mark events; stages from the marks; caps of 60 steps, 40 KB, 2,000 characters per text field) and `ExampleSHA` pins the example's source (per file: name, NUL, length, NUL, content) |
| `cmd/compare/` | `go run ./cmd/compare [-check] [ids...]` writes `patterns/<id>/results.json` for each pattern with a `compare.go`; `-check` writes nothing and exits 1 naming each stale file |
| `cmd/trace/` | `go run ./cmd/trace [-check] [ids...]` writes `patterns/<id>/trace-without.json` and `trace-with.json` for each pattern with a `trace.go`; `-check` writes nothing and exits 1 naming each stale file; a trace file without a `trace.go`, or for a scenario other than `without` and `with`, is a setup error (exit 2) |
| `build.py` | Pure `build_files(tree)` plus a thin writer: `python3.12 build.py` writes `docs/` and removes (and prunes empty folders for) files it does not produce, `--check` exits 1 naming each missing, different or extra file; `IGNORED_NAMES` are skipped by both and by the site check |
| `catalogue.py` | The patterns sorted by title and what the site may show: book references and chapters only for stamped editions |
| `src/` | Site sources. Pure modules with `*.test.js` (`quiz`, `review`, `search`, `explain` copied from the agentic-engineering hub; `predict`, `learn` (also the reader level and review mix), `persist` new; modules import nothing, and `build.py` fails on any export form other than `export function|const`) are ES modules for node and are wrapped as `window.<Name>` by `build.py`; page code (`dom`, `store` (connects `persist` to localStorage), `predict_view`, `cards_view`, `progress_view`, `level_view`, `sweep_view`, `player_view`, `app`) uses them; `build.py` concatenates all of it into the one classic script `docs/app.js` (file:// pages cannot import modules) and drops the whole-line `//` comments that hold `://`; `page.html` (the index: intro, catalogue, Review, Progress, bands; no lessons and no level picker) and `pattern.html` (a pattern's page, with the level picker from `level_control.html`) templates, `style.css`; every init in the page code returns early when an element of the other page kind (map, search, review, progress, level picker, units) is absent; `app.js` sends an old `#u-<id>` or `#u-<id>-s<n>` link opened on the index to that pattern's page |
| `diagram.py`, `trace_view.py` | The recorded run on the page: `diagram.render_sequence` draws one run as static inline SVG (a column per lane, time downward by step, arrows for message steps, dashed for drops, shaded fault spans, a band per stage; no namespace URL, no script); `trace_view` reads the trace files behind the Tree, writes each step's plain-words sentence, the step-3 block (both runs, a no-script sentence list per stage) and the player data embedded in the page data block |
| `src/player.js`, `src/player_view.js` | The step player under the diagram: pure state (bounds, "without / with" toggle landing on the same stage, faded mode on a repeat visit) tested by node; the view adds Prev, Next, First, Last, arrow keys while focus is inside, and the Deep level's raw fields |
| `render_levels.py` | HTML for the reader levels: Basics and Deep dive layers, glossary popovers (first use per unit) and band, level marks, recorded-run glosses, run tabs |
| `glossary.json`, `jargon.txt` | Glossary terms (definition <= 30 words, `see`: pattern ids) and the starter list of jargon a pattern's `plain` and `everyday` may use only if it is a glossary term |
| `checks/levels.py` | Level rules used by the `patterns` check: `level`, `plain`, `everyday`, `deep_dive`, `terms`, quiz `level`, `example.glosses`, readability (sentence average, syllable heuristic), glossary coverage |
| `render.py` | The page HTML: the catalogue (`render_map`: cards grouped by path in `paths.json` order inside `#cards`, then an "Other patterns" group; each card links `p/<id>.html`), each unit's six steps (Predict, Run, Why, Compare, Practise, Explain back) with the rail after the content, and `script_data` (the index gets the slim unit: id, title, aliases, canonical, summary, problem, use_when, path, level, lanes, checks, `predict.question`; a pattern page gets the full unit with `predict`, `pitch`, `run`, `sweep`, `trace`) |
| `docs/` | The generated static site (committed); opens from `file://`, loads nothing from the network |
| `scripts/page_check.mjs` | Plain Node: loads a built page in headless Chrome and fails on script errors, console errors, network requests or a missing disclaimer. Flags: `--reduced-motion`, `--no-js`, `--steps <file.json>` (click, expectText, expectHidden, reload, screenshot, focus, key, expectFocusWithin, expectStorage, expectTextMatches / expectTextNotMatches {selector, regex}, expectFocusNotWithin, waitVisible, waitHidden (the element must exist), expectMaxHeight {selector, px} (fails when the element is taller), type {selector, text} (sets the value and fires input); a screenshot step takes `clip`), `--screenshot <path>`, `--width <px>`, `--dark` (usage on a bad call); step `goto` (path relative to the current page's file) loads another file in the same tab, and `reload` reloads the current one; step files live in `scripts/checks/` |
| `paths.json`, `catalogue.json` | The five learning paths (pattern ids in learning order, level 1 first) and one row per planned pattern id (`written` iff its folder exists; planned rows carry an estimated level and an unchecked origin); `render_paths.py` draws the intro (site title, one sentence, the Start button to the first level 1 written pattern, else a link to `#map`) and the Coverage band; `render_pages.py` writes `docs/p/<id>.html`: the pattern's whole interactive lesson (`render_unit` in the `pattern.html` template, `../app.js`, a data block holding only that pattern), then `nav.path-nav` with previous and next links among the written patterns of its own path (the last, or a pattern in no path, links `../index.html#map`); `relink_units` rewrites `#u-<id>` and `#u-<id>-s<n>` links to that pattern's page (`p/` on the index, none on a pattern page); topbar links `../index.html#map` and `#review`; progress shares the browser's localStorage with the index |
| `stamp_hash.py` | `chapter_hash` and `prose_hash`: the hashes review stamps pin |
| `stamp.py` | Owner, or the main session under an explicit owner delegation: `make stamp-chapter P=<id> EDITION=<1\|2> BY=<name>` writes that edition's `chapter_checked` entry |
| `tests/` | unittest tests for the checks and the planted-fault exit bar |
| `plans/` | The plan and its review |
| `LICENSE`, `README.md` | Licence and front door |

## What `make verify` runs

| Check | What it does |
|---|---|
| leak | Every tracked or unignored file, names and contents, against the deny list in `$DENY` (default `~/.config/software-design-patterns/leak-words.txt`); skipped without a list unless `REQUIRE_DENY=1` |
| format_lint | Book numbering tokens, quoted spans over 15 words, blockquotes in notes, images, book citation form |
| disclaimer | README line outside code fences, and a visible `id="disclaimer"` element (no hidden ancestor) in every `docs/**/*.html` page; `docs/index.html` required once `docs/` exists |
| patterns | Every `patterns/<id>/pattern.json`: required fields, word caps, flow, lanes, origin, references, chapters, quiz, pitch and `predict` shapes (three options, one correct), `level`, `plain`, `everyday`, `deep_dive`, `terms` and glosses (`checks/levels.py`), the `example.expect` arms (exactly one block starting `without ` then one starting `with `), each flow tag emitted by a `Mark(node, "tag")` call (comments ignored), and a `reviewed` stamp |
| notes | Every `notes/<id>.md` parses, relates only to written patterns, and has well-formed quiz cards; no stray `.checks.json` |
| readme | The README's patterns table equals what `readme_table.py` generates from the results files |
| stamps | `chapter_checked`, `overlap_checked` and `owner_read` hashes match the current content (`overlap_checked` also needs a `source`); release gate: a written pattern with neither a current `overlap_checked` nor `owner_read` fails as `<id>: not overlap-checked` |
| examples | Builds each pattern once and runs it five times; every stdout equals `example.expect` |
| comparisons | For each pattern with a `compare.go`: builds once, runs `compare` three times; the outputs are byte-equal, equal to `results.json`, parse as JSON with the header fields, and a `safety` report has a no-fault group |
| catalogue | `catalogue.json` and `paths.json`: unique ids, status matches `patterns/` folders both ways, every id in exactly one path, level 1 first and `requires` before dependants, a written pattern's path and level equal its row |
| traces | Every pattern has `trace.go` and both trace files; each parses, is integers only, has schema 1, the caps (60 steps, 40 KB, 2,000 characters per text, no absolute path), stage tags from the pattern's `flow`, lanes from its `lanes`, and an `example_sha256` equal to the hash of the folder's non-test `.go` files; a fresh `trace` run (built binary) twice is equal to each file byte for byte; a trace file without `trace.go` or for another scenario fails; stage 0 starts at step 1 and each stage starts at its `mark <tag>` step (or the first step noted `window start`); the header `window` equals `example.trace_window` |
| site | `docs/` equals a fresh build (`build:`), no network reference under `docs/`, fail-closed (`external:`): in HTML and SVG any attribute value with `://` or a leading `//` except `<a href>`; in JS and CSS any `://`, `url(//`, `@import`, `fetch(`, `XMLHttpRequest`, `WebSocket`, `EventSource`, `sendBeacon`, `import(`; elsewhere any `://`; a future module that needs one changes the rule explicitly, a non-text file (`build:`), every in-page `#id` link resolves (`anchors:`) |
| complexity | No Python function over 25 decision points |
| go | `gofmt -l .` (any listed file fails), `go vet ./...`, `go test ./...`, `go run ./cmd/simlint .` (which also holds Go to 25 decision points) |
| unittest | `python3.12 -m unittest discover -s tests` |
| node tests | `node --test src/*.test.js` (run by `make verify` after the unittests; not a `verify.py` check) |

## Pattern contract

Fields, stamps, the example and the comparison are specified in `plans/plan.md` ("Per-pattern contract", "Simulation harness", "Copyright", "Checks").

## Avoid list (seed; the owner extends it)

New patterns must not use these scenario topics:

- Social-network home-timeline fan-out
- A résumé or profile as a document
- On-call doctors and write skew
- Meeting-room booking conflicts
- Page-view counters
- Unix log-analysis pipelines
- Shopping carts
- A bank transfer between two accounts (read skew)
- Two people watching a live sports score (linearizability)
- Claiming a unique username (uniqueness constraint)
- Double-spending an account balance
- Conflicting moves in a multiplayer game
- Retail sales fact tables (data warehousing)
- An uploaded image resized by a background worker

## Commits

Write the message to a file and use `git commit -F <file>`. No `Co-Authored-By` trailer.
