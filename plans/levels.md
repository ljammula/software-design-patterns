# UX design: every skill level

Extends `plans/ux.md`. Goal: a newcomer who has never run a database, a working engineer brushing up, and a
senior engineer checking edge cases each get a useful page, from the same pattern data, without three copies of
the content.

## Readers

| Level | Who | Needs | Default view |
|---|---|---|---|
| 1 Newcomer | Student or early-career engineer; knows what a server and a network request are | Plain words first, terms defined where they appear, no setup to see results, a suggested order | Plain summary, everyday comparison, predict, recorded run, glossary popovers; jargon-heavy fields folded |
| 2 Practitioner | Builds services; half-knows the pattern | The six-step loop as in `plans/ux.md` | Everything in `plans/ux.md` |
| 3 Expert | Designs systems; wants limits and edge cases | Failure modes, parameter limits, the paper, the code | Practitioner view plus "Deep dive" open and the Go source link first |

The level is a reader setting (`sdp-learn.level`, default 2, chosen in one control in the top bar: "Show me:
Basics / Standard / Deep"). It only changes what is open or folded and the review deck's mix; it never hides
content from search or from readers without scripts (all layers are in the HTML; without scripts every layer is
shown, Basics first).

## New pattern data

| Field | Shape | Rule (checked by `checks/patterns.py`) |
|---|---|---|
| `level` | 1, 2 or 3 | how much background the pattern assumes; paths list level 1 patterns first |
| `plain` | string, <= 50 words | the idea in everyday words; every glossary term it uses is defined in `glossary.json`; average sentence <= 20 words; no term from the jargon list outside glossary terms |
| `everyday` | string, <= 40 words | one everyday comparison (original, not from any book; no avoid-list topics) |
| `deep_dive` | list of 2-5 `{point, why}` | edge cases and limits for experts (e.g. sloppy quorums, read repair, clock-based versions); `why` <= 60 words |
| `checks[].level` | 1, 2 or 3 | each quiz card's level; review draws cards at or below the reader's level, plus one above per session |
| `terms` | list of glossary keys used by this pattern | each key exists in `glossary.json` |

`glossary.json` at the repo root: `{ "<term>": {"definition": <= 30 words, "see": [pattern ids]} }`, original
definitions. The build wraps the first use of each listed term in each unit in `<dfn>` with a `<details>`
popover (no script needed); a Glossary band lists all terms A-Z with links.

## Page changes

| Place | Change |
|---|---|
| Top bar | "Show me: Basics / Standard / Deep" (radio group, saved locally); "New here? Start with the path" link |
| Each unit | A "Basics" block above Predict: `plain`, `everyday`, the lanes as a labelled picture ("writer, reader, three copies"); "Deep dive" block after Explain back |
| Patterns map | Cards show a level marker (one, two or three filled dots plus the word Basics / Standard / Deep) and "Learn first: ..." from `requires` |
| Paths band | Each path lists patterns in prerequisite order, level 1 first, with "about N minutes" from the explain walkthrough |
| Run it | Two tabs: "See the recorded run" (default, no install) and "Run it yourself" (install Go 1.26, clone, one command; copy button) |
| Recorded output | Each line of the `without`/`with` blocks gets a one-line plain gloss in a `<details>` ("write acknowledged: true" -> "enough copies said they stored it") from an optional `example.glosses` map |
| Quiz | Level marker per card; Basics cards ask about the scenario, Deep cards about limits |

## Readability checks (in `make verify`)

| Check | Rule |
|---|---|
| Plain language | `plain` and `everyday`: average sentence length <= 20 words, no word over 4 syllables except glossary terms (a stdlib syllable heuristic), no term from `jargon.txt` unless it is a glossary term |
| Glossary coverage | every term in `terms` exists; every glossary term appears in at least one pattern; definitions <= 30 words |
| Levels | every path lists patterns in an order where no pattern precedes one it `requires` |

## Tests

- Python: field rules, readability heuristic (fixed sentences with known counts), glossary coverage, path order.
- Node: level setting state in `learn.js`; review deck mix by level.
- page_check: level toggle switches folded blocks; no-JS shows all layers; a glossary popover opens by keyboard.
- Screenshots read by the main session: a unit at each level, 1280 and 390 wide.

## PR

New PR 3c after 3b-1: about 12 files, 900 lines, plus content for `quorum_reads_writes` (level 2, plain,
everyday, deep_dive, terms, quiz levels, glosses) written from the pattern's own sources. Every later pattern PR
writes these fields too (the `patterns` check requires them).
