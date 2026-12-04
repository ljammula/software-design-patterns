# UX design: attention and learning

Scope: the learning experience of the static site in `docs/`. Extends `plans/plan.md` (Site, Phases 3b, 4,
6a-6d, 11); every constraint there holds (file://, no external loads, system fonts, stdlib tooling, original
content, visible `id="disclaimer"` footer, no book cover or branding).

Reader: the owner, brushing up on patterns already half-known. The design therefore favours recall over
first exposure: the page asks before it tells.

Evidence notes name the effect and a source from memory; none was fetched for this document. Mark: [unverified]
until a PR that prints a citation on the page checks it against the paper.

Principles: ask before telling; the recorded run is the feedback; every unit is the same six-step loop
(Predict, Run, Why, Compare, Practise, Explain back); sessions end; progress reports memory, not activity;
every reveal is a `<details>` that scripts upgrade and never gate.

## Learning techniques

| Technique | Evidence note [unverified] | Where | Interaction | Data |
|---|---|---|---|---|
| Prediction, pretesting | Pretesting effect: a wrong guess before study improves later recall (Richland, Kornell, Kao 2009) | Landing hero; step 1 of each unit | Read the setup lines, pick one of three outcomes for the `without` arm, press "Run it"; the recorded `without` block appears, then the `with` block | New `predict` in `pattern.json` (`question`, 3 `options` with `correct`, `why`); `example.expect` split by build into setup, `without`, `with`, conclusion blocks |
| Hypercorrection | Confident errors, once corrected, are remembered best (Butterfield, Metcalfe 2001) | Prediction and every quiz question | Two submit buttons: "Check, I'm sure" and "Check, I'm guessing". Sure and wrong: the `why` is shown first and the card returns at the end of the session. Guessing and right: the card stays in its box | `checks[]` as written; one extra bit per answer in local state |
| Retrieval practice | Testing effect: recall beats rereading for retention (Roediger, Karpicke 2006) | Step 5 Practise; Quiz band | One question at a time, options shuffled by seed, `why` for the chosen and the right option | `checks[]`; hub `quiz.js` |
| Spacing | Distributed practice beats massed (Cepeda et al. 2006 meta-analysis) | Review band; "Due today" line in the hero | Leitner boxes at 1, 2, 4, 8, 16 days; at most 10 new cards a day; the session ends with the next due date | Hub `review.js` state |
| Interleaving | Mixing categories improves discrimination (Rohrer, Taylor 2007; Kornell, Bjork 2008) | Review queue; Choosing band | Queue reordered so neighbours come from different patterns; Choosing cards ask "which pattern fits" with the `confused_with` pattern as a distractor | `confused_with[]`, `use_when`, `paths.json` scenarios |
| Contrasting cases | Comparing two cases that differ in one feature exposes the feature (Schwartz, Bransford 1998) | Step 2 Run; step 4 Compare | `without` and `with` shown side by side; lines that differ are marked; in the player (6c) a toggle flips arms at the same step | `example.expect` blocks; `results.json`; traces |
| Worked example, then faded | Worked-example effect (Sweller, Cooper 1985); fading steps (Renkl, Atkinson 2003) | Step 3 Why; player | The flow stages list the full run; on a second visit the player hides each step's output behind "What happens next?" | `flow[]`, trace `steps`, local "seen" flag |
| Generation over a parameter sweep | Generation effect (Slamecka, Graf 1978) | Step 4 Compare, "Try the numbers" | A grid of every W, R pair for N=3: mark the cells you expect to return a fresh read, press "Check"; cells fill with the recorded outcome and the count you got right | New `sweep.json`, precomputed by Go: one row per parameter combination with outcome counts over the comparison's cases |
| Dual coding | Words plus a matching picture beat words alone (Paivio 1986; Mayer's contiguity principle) | Sequence diagram and player | The current step's sentence sits beside its lit arrow, never in a separate pane | Trace steps, `lanes[]`, `stages` |
| Concreteness | Concrete case first, rule second (concreteness fading: Fyfe et al. 2014) | Unit order | The feature-flag scenario and its run come before "W + R > N"; the rule is the last line of the reveal | `problem`, `example.expect` conclusion block |
| Curiosity gap | Curiosity rises when a specific gap is made visible (Loewenstein 1994) | Hero; pattern cards | The hero states the setup and stops one line before the outcome; each card shows the pattern's `predict.question`, not its summary, until answered | `predict.question` |
| Elaborative interrogation, self-explanation | "Why is this true?" prompts aid retention (Pressley et al. 1987; Chi et al. 1994) | After each reveal; step 6 Explain back | One "Why did the first reply come from r3?" prompt with a hidden answer; then the 60-second pitch with the rubric as a self-check list | `pitch.prompt`, `pitch.rubric[]`; new optional `predict.why_prompt`, `predict.why_answer` |
| Goal gradient, honestly | Effort rises near a visible goal (Kivetz, Urminsky, Zheng 2006) | Unit rail; lane strip on each card | Six rail marks fill as steps are done in this browser; no pre-filled progress, no totals across days | Local state only |
| Calibration | Judging one's own confidence improves study choices (Dunlosky, Rawson 2012) | End of a review session | One line: "Sure and right 6, sure and wrong 1, guessing 3" with links to the wrong ones | Local state |

## Attention

| Device | Design |
|---|---|
| First-screen hook | The hero is a question, not a title: the setup lines of one pattern, three outcome buttons, "Run it". No carousel. From PR 6d the same hero plays the recorded run and stops at the step before the outcome until a prediction is made |
| Choice of hero pattern | Deterministic: the first pattern in catalogue order whose prediction is unanswered in this browser; none left, the earliest due card |
| Hierarchy | One loud element per screen: the prediction question (largest type). Site title is small in the top bar. Outcome words "stale" and "fresh" are the only coloured text in a run |
| Signature element | The lane strip: one small cell per lane of the pattern (writer, reader, r1, r2, r3). It is the card's identity, the diagram's header and the progress mark (cells fill by Leitner box) |
| Motion | One orchestrated moment: the reveal prints the recorded lines top to bottom over at most 1.2 s. Everything else moves only in answer to a press. Under `prefers-reduced-motion: reduce` the reveal is instant, the hero never autoplays and starts on its last step (hub `hero.js` behaviour) |
| Copy | Buttons say what happens: "Run it", "Check, I'm sure", "Show why", "Export progress", "Erase progress". Feedback states the fact: "The read returned version 1: stale." No praise words, no exclamation marks |

### Visual direction

| Axis | Choice | Reason |
|---|---|---|
| Concept | A run sheet: lanes run down the page, and the unit's left rail is a lane too | The subject is messages between lanes over time; the layout uses the diagram's own grammar |
| Body type | Existing serif stack (`Iowan Old Style`, `Palatino Linotype`, Charter, Georgia) at 1.0625rem/1.6, measure 68ch | Long-form reading |
| Display type | The same serif at 600, `clamp(1.7rem, 4.5vw, 2.6rem)`, for prediction questions only; unit titles one step down | Type size carries the hierarchy; one family, two roles |
| Interface type | `system-ui` 0.95rem for buttons, rail, counts | Separates controls from content |
| Recorded output | `ui-monospace` stack, only for text the simulation printed | Mono means "the machine said this" |
| Colour roles | `--bg #eef1f4`, `--surface #ffffff`, `--ink #11202d`, `--accent #1f4fd8` (controls and focus only), `--without #8a4b00` (amber: stale, lost, wrong), `--with #0a6b4f` (green: fresh, held) with dark-scheme pairs | Two semantic colours map to the two arms everywhere: run text, table columns, diagram arrows |
| Colour is never alone | `without` also carries a dashed left border and the word; `with` a solid border and the word | Colour-blind and monochrome readers |
| Layout | Left aligned, one column; from 1100px a sticky 9rem rail to the left of the unit lists the six steps | The rail is a real sequence, so it is numbered |

### Banned

| Anti-pattern | Rule here |
|---|---|
| Guilt streaks | No streak counter, no "you missed N days"; an overdue card is just due |
| Fake scarcity or urgency | No timers, countdowns or "only today"; the 60-second pitch is untimed |
| Infinite feeds | Every list is finite and its length is shown; a session ends with a closing line |
| Confirmshaming | Both choices in a confirm are neutral verbs ("Erase", "Keep") |
| Nagging | No modal, toast or banner the reader did not ask for; nothing reappears after dismissal |
| Notifications | No Notification API, no badge API, no title-bar counters, no sound |
| Unearned badges | No badges, points, levels or confetti; no pre-filled progress |
| Variable rewards | Feedback is the same form every time: the recorded output and the `why` |
| Dark defaults | Nothing is stored before the first answer; the first save shows where it is kept and how to erase it |

## Progress and memory

| Item | Design |
|---|---|
| Storage | `localStorage` only, two keys: `sdp-review` (hub `review.js` state, schema unchanged so hub fixes copy across) and `sdp-learn` (`{v:1, predict:{<id>:{choice, correct, sure, day}}, steps:{<id>:[...]}, sure:{<cardKey>:bool}}`) |
| Corrupt or unavailable storage | A bad value is kept under `<key>-corrupt`, never erased (hub behaviour), and the page starts empty and says so. With no storage, the Review band says: "Progress can't be saved in this browser; export it before leaving." |
| Export | "Export progress" writes one file, `patterns-progress.json`: `{v:1, review:<state>, learn:<state>}`, keys sorted, via a Blob download; no network |
| Import | A file input; the file is validated whole (`review.parseState` plus `learn.parseState`) before anything is replaced; a bad file names the bad field and changes nothing |
| Merge on import | Replace, after an inline "Replace progress in this browser with the file? Replace / Keep" |
| Reset | "Erase progress" turns into an inline two-step: "Erase 23 answers stored in this browser? Export first / Erase / Keep". Erase removes both keys and the `-corrupt` copies |
| Privacy line | Next to the controls: "Stored only in this browser. Nothing is sent anywhere." |

## Accessibility

| Area | Rule |
|---|---|
| No scripts | Prediction, quiz options, "why" and the rubric are `<details>`; runs, tables and diagrams are static HTML or SVG. Review, search, export and the rail carry `hidden` and are shown by script; a `<noscript>` line says what scripts add |
| Keyboard | Everything is a native `button`, `input`, `a` or `summary`. Options are a radio group (arrow keys move, Space selects). Player keeps the hub keys (Left, Right, Home, End) and acts only while focus is inside it. No single-key shortcuts outside a focused widget |
| Focus order | DOM order equals reading order: skip link, top bar, hero question, options, submit, reveal, next step. The rail comes after the unit content in the DOM and is placed left by CSS grid. Focus is never moved by a reveal; the next control is the next tab stop |
| Reveals | One `aria-live="polite"` region per unit announces the outcome sentence ("Recorded run: the read returned version 1, stale. Your prediction: fresh."); the visual reveal has `aria-hidden` while it animates and is readable in place afterwards |
| Contrast | Body and control text at least 4.5:1, large type and focus rings at least 3:1, both schemes; a test computes the ratios from the tokens |
| Targets | Buttons and options at least 44 by 44 CSS px; focus ring 3px `--accent`, offset 2px |
| Zoom and width | No horizontal scroll at 320px or at 200% zoom, except inside `pre` and tables, which scroll on their own with `tabindex="0"` |

## Wireframes

Landing, first screen:

```text
+--------------------------------------------------------------------------+
| Data system patterns                    Patterns  Review (3 due)  Search |
+--------------------------------------------------------------------------+
|  [w][rd][r1][r2][r3]   Quorum reads and writes                           |
|                                                                          |
|  A flag is off on three replicas. A writer turns it on and               |
|  one replica acknowledges. A reader asks, and the first                  |
|  reply comes from the replica that lags.                                 |
|  What does the reader get?                         <- largest type       |
|  ( ) The new value, the write was acknowledged                           |
|  ( ) The old value                                                       |
|  ( ) An error, the replicas disagree                                     |
|  [ Run it, I'm sure ]  [ Run it, I'm guessing ]                          |
|  3 cards due today. 1 of 14 patterns started.      Open the full unit    |
+--------------------------------------------------------------------------+
|  Patterns (14 written, 34 planned)   [ search.................. ]        |
|  [####-] Quorum reads and writes     [-----] What does the reader ...?   |
+--------------------------------------------------------------------------+
|  Independent of the authors and O'Reilly ...            id="disclaimer"  |
+--------------------------------------------------------------------------+
```

Pattern unit (wide screen; the rail drops above the title under 1100px):

```text
+-----------+--------------------------------------------------------------+
| 1 Predict | Quorum reads and writes               [w][rd][r1][r2][r3]    |
|   done    | also: quorum consensus, weighted voting, R + W > N           |
| 2 Run     |                                                              |
|   done    | 1 Predict   What does the reader get?   You said: new value  |
| 3 Why     |                                                              |
|   here    | 2 Run       without (W=1 R=1)         | with (W=2 R=2)       |
| 4 Compare |             write acked: true         | write acked: true    |
| 5 Practise|           ¦ read: off (v1): stale     | read: on (v2): fresh |
| 6 Explain |             W + R = 4 is above N = 3.                        |
|   back    |                                                              |
|           | 3 Why       Why did the first reply come from r3?  [Show why]|
| 2 of 4    |             Flow: write > write_acked > read > read_resolved |
| questions |             [sequence diagram + player, PR 6b/6c]            |
| held 2+   |                                                              |
| days      | 4 Compare   With and without table (PR 4)                    |
|           |             Try the numbers:   R=1  R=2  R=3                 |
|           |                          W=1   [ ]  [ ]  [ ]   mark the      |
|           |                          W=2   [ ]  [ ]  [ ]   fresh cells   |
|           |                          W=3   [ ]  [ ]  [ ]   [ Check ]     |
|           |             Use when / Not for / Cost / Breaks when          |
|           | 5 Practise  Question 1 of 4 ...  [Check, sure] [Check, guess]|
|           | 6 Explain   In 60 seconds, explain to a colleague ...        |
|           |    back     [Show the checklist]   References                |
+-----------+--------------------------------------------------------------+
|  Independent of the authors and O'Reilly ...            id="disclaimer"  |
+--------------------------------------------------------------------------+
```

## Features, ranked by learning value per effort

Rank 1 is the best ratio. "Core" is the must-have set for PR 3b.

| Rank | Feature | PR | Size | Module (hub origin) | Core |
|---|---|---|---|---|---|
| 1 | Predict-then-reveal on each unit and in the hero, static `<details>` plus script upgrade | 3b | 4 files, 220 lines | new `src/predict.js`; `build.py` splits `example.expect`; `checks/patterns.py` checks `predict` | yes |
| 2 | Quiz with `why` feedback | 3b | in plan | `quiz.js` copied unchanged | yes |
| 3 | Spaced review, session end line, "due today" in hero | 3b | in plan | `review.js` copied unchanged | yes |
| 4 | Progress store: two keys, export, import, erase, privacy line | 3b | 2 files, 160 lines | new `src/learn.js` (pure state, parse, serialise); view code from hub `app.js` export/import | yes |
| 5 | Sure or guessing on every answer, with the hold and return-this-session rules | 3b | 80 lines in `learn.js` | wraps `review.review`; `review.js` untouched | yes |
| 6 | Explain back: pitch prompt, rubric as a self-check list | 3b | 60 lines | extends `explain.js` (replaces the learn-prompt block's position, keeps it) | yes |
| 7 | Unit rail and lane strip as progress | 3b | 120 lines CSS, 50 JS | `learn.js` `stepsDone`, `stripLevel` | yes |
| 8 | Search over patterns | 3b | in plan | `search.js` copied unchanged | yes |
| 9 | Visual direction: tokens, type scale, arm colours, reveal motion | 3b | `style.css` +150 lines | none | yes |
| 10 | Side-by-side arms with differing lines marked | 3b | 40 lines Python | `build.py` | defer if 3b is over budget |
| 11 | "Try the numbers" sweep grid | new 4b | 6 files, 350 lines | new `src/sweep.js`; `patterncli sweep`; `sweep.json`; `checks/sweeps.py` | no |
| 12 | "Why" prompt under the With and without table | 4 | 30 lines | `compare.js` | no |
| 13 | Interleaved queue and "which pattern fits" cards | new 5b, after 4 patterns exist | 3 files, 150 lines | `learn.js` `interleave`; `quiz.js` `buildDeck` scenarios | no |
| 14 | Contrast toggle: flip arms at the same step | 6c | 60 lines | `player.js` `runs` | no |
| 15 | Faded player: "What happens next?" on a second visit | 6c | 80 lines | `player.js` (new `concealed` flag in state) | no |
| 16 | Hero plays the recorded run and stops before the outcome | 6d | 70 lines | `hero.js` (new `gate` index: `tick` holds there until `engage`) | no |
| 17 | Session calibration line | 11 | 40 lines | `learn.js` `calibration` | no |
| 18 | Printed evidence notes with checked citations (an "How this page teaches" note) | 11 | 1 note | Notes band | no |

PR 3b grows from the plan's 14 files, 1,200 lines to about 18 files, 1,900 lines. Split if it passes 2,000:
3b-1 holds ranks 1-9 (the learning core), 3b-2 holds Coverage, pattern pages, `paths.json`, `catalogue.json`
and the public flip.

### New data contracts

| File | Shape | Written by | Checked by |
|---|---|---|---|
| `pattern.json` `predict` | `{question, options:[{text, correct, why}] (exactly 3, one correct), why_prompt?, why_answer?}`; word caps as for `checks` | author | `checks/patterns.py` |
| `example.expect` blocks | Blank-line separated; exactly one block starts `without `, exactly one starts `with `; blocks before are setup, blocks after are conclusion. The build prints only setup blocks above a prediction control | author; frozen by `checks/examples.py` | `checks/patterns.py` |
| `patterns/<id>/sweep.json` (4b) | `{params:[{name, values}], rows:[{values, cases, correct, progress}]}`, integers only, rows in parameter order | `go run ./cmd/compare -sweep` | `checks/sweeps.py` re-runs and requires byte equality |

## Tests

| Feature | Node unit tests (pure logic) | `page_check.mjs` | Screenshot read by the main session |
|---|---|---|---|
| Predict | `predict.test.js`: grading, announcement text, state after answer, hero pattern choice | Pick an option, press "Run it": revealed text equals the `without` block; live region text set; no console error, no request | Hero at 1280 and 390 wide, light and dark, before and after reveal |
| Expect split, `predict` check | Python `tests/test_build.py`, `tests/test_patterns.py`: missing arm, two arms, wrong option count, two correct options each fail | Scripts disabled: setup, both arms, quiz text and disclaimer are in the DOM and visible once `details` are opened | - |
| Quiz, review, search | Hub tests copied with the modules | Answer a card; reload; the due count drops by one | Review band, session end line |
| Sure or guessing | `learn.test.js`: the four (correct, sure) cases map to advance, hold, reset, reset-and-requeue; input state never mutated | Both submit buttons reachable by Tab; the requeued card reappears last | - |
| Progress store | `learn.test.js`: round trip serialise and parse, sorted keys, each invalid field rejected with its name, import changes nothing on error | Export produces a Blob URL download and no request; import of a bad file leaves `localStorage` unchanged; erase removes both keys | Erase confirm state |
| Rail and strip | `learn.test.js`: `stepsDone`, `stripLevel` from state | Rail follows unit content in DOM order; tab order equals reading order | Unit at 1280 (rail left) and 390 (rail on top) |
| Motion | - | Run with `prefers-reduced-motion: reduce` emulated: no running animations after the reveal; hero starts on the last step (6d) | - |
| Contrast | Python `tests/test_site.py`: WCAG ratio of every text and background token pair in both schemes | - | Dark scheme unit |
| Banned list | Python test greps `docs/` for `Notification`, `setAppBadge`, `fetch(`, `XMLHttpRequest`, `sendBeacon`, `streak` | No network request during a full prediction, quiz and export pass | - |
| Sweep grid (4b) | `sweep.test.js`: scoring of marked cells against rows; Go test for row order and counts | Mark cells, press "Check": each cell's text equals the row's outcome | Grid after reveal |
| Player fading, contrast toggle (6c), hero gate (6d) | `player.test.js`, `hero.test.js` extended: `concealed` and `gate` transitions | Hero holds at the gate step until a prediction is made | Hero mid-run |

## Open

| # | Question | Recommendation |
|---|---|---|
| 1 | Two submit buttons (sure, guessing) or one? Two adds reading load on every question | Two; it is the only input hypercorrection and calibration need, and it costs no extra press |
| 2 | Is `predict` a new authored field, or the first entry of `checks`? | New field: its options describe the run's outcome, and it must not also appear as a review card on the same day |
| 3 | `sweep.json` for a `safety` comparison is outside the plan's comparison contract (only `cost` has `Params`) | Add an optional `Sweep` to the contract in PR 4b, quorum only at first |
| 4 | Import replaces; a merge (keep the higher box per card) is possible | Replace until a second device is in use |
| 5 | Evidence notes are from memory | Check each against its paper before rank 18 prints them on a page |

## Decisions (main session, owner-delegated, 2026-12-04)

| Open # | Decision |
|---|---|
| 1 | Two submit buttons: "Check, I'm sure" and "Check, I'm guessing" |
| 2 | `predict` is a new authored field in `pattern.json` |
| 3 | The sweep grid is PR 4b; the comparison contract gains an optional `Sweep` there |
| 4 | Import replaces, after the inline confirm |
| 5 | Evidence notes stay [unverified] until checked against each paper in PR 11 |
| Split | PR 3b becomes 3b-1 (ranks 1-9, the learning core) and 3b-2 (Coverage, pattern pages, `paths.json`, `catalogue.json`, public flip, Pages) |
