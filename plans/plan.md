# Plan: software-design-patterns, a measured companion to DDIA 2e

Status: v2, 2026-12-03, review applied (`plans/plan-review.md`: 2 blockers, 11 major, 14 minor, all accepted with
the three changes listed under Decisions) and the owner's language decision folded in (simulations in Go, site
tooling in Python). Nothing built: the repo is a local git folder with no commits and no
remote; the notes repo `~/code/software-design-patterns-notes` holds only the claims audit.

## Verification

Every factual claim below carries one of these marks, or sits in a row that does.

| Mark | Meaning |
|---|---|
| [cmd] | checked by a command in the main session (`~/code/software-design-patterns-notes/claims-audit-2026-12-03.md`) |
| [fetch] | read from a fetched page by the plan author or the reviewer |
| [snippet] | seen only in a web-search result snippet; the page itself was not fetched |
| [unverified] | no source; the owner's copy of the book, or a later fetch, settles it |

The book's text was not read by anyone working on this plan. O'Reilly returns 403 to fetches [fetch].

## Goal

A public learning repo and static site that teaches the design patterns of *Designing Data-Intensive
Applications, 2nd edition* (Martin Kleppmann and Chris Riccomini, O'Reilly, 2026; paperback ISBN 9781098119065,
ebook 9781098119027 per the author's page [cmd]; the owner's copy confirms) the way `~/code/agentic-engineering`
(the hub) teaches agent patterns: one folder per pattern with the concept in original words, a runnable example,
a recorded step trace with a step player, and a "with and without" comparison decided in code. Every example is
a seeded, deterministic simulation written in Go (stdlib only); no model and no network are involved. The site
tooling stays Python stdlib, copied from the hub.

Done when (release 1):

- The site is live on GitHub Pages and opens from `file://`.
- The 14 release-1 patterns are written, each with example, trace, diagram and comparison; the Coverage band
  lists the catalogue (48 planned ids) as written or planned.
- `make verify` passes with go1.26.3 and Python 3.12: results and traces re-run to byte-identical files, the
  whole-tree leak check passes with `REQUIRE_DENY=1`, and the format checks pass.
- All 14 carry `reviewed` (mechanism), `chapter_checked` (owner only) and `overlap_checked` or `owner_read`
  (see Copyright).

Release 2 is the rest of the catalogue in batches; it has no date.

## Non-goals

- No book content: no quoted passages, figures, tables, listings or exercise text, no redrawn figures, and no
  reuse of the book's own illustrative scenarios. The book is cited by chapter number and title only.
- No summary of the book. A page teaches one mechanism and points to the chapter.
- No affiliation: every page carries one fixed line saying the site is independent of the authors and O'Reilly.
- No real databases, containers or network calls.
- No model harness: no `harness/model.py`, `AE_MODEL`, token counts, prices or promptfoo bridge.
- No evidence imports from other repos (`data/aag`, `data/configs`, `data/track2`, the demo video).
- No third-party Go, Python or JS packages: Go stdlib (one `go.mod` at the root), Python stdlib, plain browser JS.
- No goroutines or real time in simulations; all concurrency is the single-threaded event queue.
- No performance claims about real systems. Every comparison table carries one fixed sentence saying the numbers
  describe the simulator.
- No shared package with the hub in release 1. Chapter 14 (ethics) gets notes, not simulated patterns.

## Prior art (2026-12-03)

| Project | What it gives | Licence | Use |
|---|---|---|---|
| [ept/ddia-references](https://github.com/ept/ddia-references) | Per-chapter literature references; lists chapters 1-12, no mention of the 2nd edition [fetch] | Creative Commons [cmd]; BY-NC 4.0 [fetch] | Link only; do not copy its lists |
| [ept/ddia2-feedback](https://github.com/ept/ddia2-feedback) | Feedback tracker for 2nd edition drafts | none [cmd] | Not used |
| [ept/hermitage](https://github.com/ept/hermitage) | Isolation tests run by hand on real databases | CC BY 4.0, README badge, no LICENSE file [cmd] | Reference for transaction patterns |
| [jepsen-io/maelstrom](https://github.com/jepsen-io/maelstrom) | Runs a learner's node binaries on a simulated network (Clojure, JVM) [fetch] | EPL-1.0 [cmd] | "Go further" link; too heavy to be the harness |
| jepsen-io/jepsen | Fault-injection tests of real databases | [unverified] (no SPDX id, no README line [cmd]) | Reference links only |
| hydro-project/hydro | Rust framework for distributed programs | Apache-2.0 [cmd] | Not used |
| AnySystem | Rust crate for deterministic simulation in teaching; processes may be written in Python | MIT OR Apache-2.0 [snippet] | Read before PR 1 for interface ideas; no dependency |
| simloom, simloop (PyPI) | Deterministic asyncio simulation | simloom Apache-2.0 [snippet]; simloop [unverified] | Not used |
| abhishek08aug/litedb | Stdlib Python WAL, LSM, B+ tree, MVCC, Raft, consistent hashing; not a DDIA companion (reported by the review) | [unverified] | Read before PR 5; no code copied |
| `~/code/agentic-engineering` | Site, checks, quiz, review, player and comparison machinery | Apache-2.0, same owner | Copied and cut (see Reuse) |

"No public repo pairs DDIA's patterns with runnable simulations and scored comparisons" is [unverified]: two
searches found none, which is not proof.

## Where things stand

| Piece | State |
|---|---|
| `~/code/software-design-patterns` | `main`, no commits, no remote; `plans/` holds this file and the review |
| Hub code | `build.py` 671 lines, `verify.py` 832, `record.py` 414, `diagram.py` 240, `compare_run.py` 198, `compare_check.py` 197, JS without tests 1,534; `tests/test_build.py` 645 and `tests/test_verify.py` 907, both built on AAG and prices fixtures [cmd]. 107 lines of `build.py` name AAG, configs, track 2, video, prices, concepts, evidence, models, tokens or cost, and the AAG bundle shape runs through its render functions (review) |
| Hub CI | `verify` workflow disabled by the owner to save Actions spend [cmd] |
| Toolchains on the owner's Mac | Go go1.26.3 darwin/arm64 (`go version`, run by the plan author) [cmd]; Python 3.9.6 and 3.12 only [cmd] |

Chapter titles. Part numbers are left out: none is verified.

| Ch | Title | Mark |
|---|---|---|
| 1 | Trade-Offs in Data Systems Architecture | [snippet] |
| 2 | Defining Nonfunctional Requirements | [unverified] |
| 3 | Data Models and Query Languages | [snippet] |
| 4 | Storage and Retrieval | [snippet] |
| 5 | Encoding and Evolution | [snippet] |
| 6 | replication (title unknown) | [unverified] |
| 7 | sharding (title unknown) | [unverified] |
| 8 | Transactions | [unverified] |
| 9 | The Trouble with Distributed Systems | [snippet] |
| 10 | Consistency and Consensus | [snippet] |
| 11 | Batch Processing | [unverified] |
| 12 | stream processing (title unknown) | [unverified] |
| 13 | A Philosophy of Streaming Systems | [snippet] |
| 14 | Doing the Right Thing | [snippet] |

1st edition (2017, ISBN 978-1-449-37332-0), chapter titles read from the owner's copy [owner copy]:
1 Reliable, Scalable, and Maintainable Applications; 2 Data Models and Query Languages; 3 Storage and
Retrieval; 4 Encoding and Evolution; 5 Replication; 6 Partitioning; 7 Transactions; 8 The Trouble with
Distributed Systems; 9 Consistency and Consensus; 10 Batch Processing; 11 Stream Processing; 12 The Future of
Data Systems.

Pages cite both editions (owner decision, 2026-12-03): a 1st-edition chapter now, checked against the owner's
copy; a 2nd-edition chapter only once the owner has that copy. The per-id 1st-edition placement is drafted in
the notes repo from the contents pages; it is [unverified] until the owner stamps each pattern. The 2nd-edition
chapter numbers used elsewhere in this plan are [unverified].

## Decisions

| Decision | Decided by |
|---|---|
| Repo name `software-design-patterns`; DDIA 2e as the source; hub working style (small PRs with exit bars, `make verify` as merge gate, live validation, notes repo) | owner |
| Only original text and code; chapter citations only | owner |
| Accept B1, B2, M1-M11, m1-m14 with the review's fixes, except the M1, m3 and ISBN rows below | main session |
| Simulator, every example, comparison, test and the trace recorder are Go: stdlib only, one `go.mod` at the root, `math/rand/v2` seeded PCG for all randomness, integer virtual time and metrics. Site tooling (`build.py`, `verify.py`, catalogue, `src/*.js`) stays Python stdlib copied from the hub | owner asked for Go (2026-12-03); the Go/Python split is the main session's recommendation |
| No goroutines, channels, `select`, `sync` or `time.Now` in `patterns/` and the sim package, enforced by a check in verify; map iteration sorted; `Net`, `Clock`, `Disk` interfaces declared in the consuming package | main session (2026-12-03), following from the Go choice and the owner's design standard |
| M1 after the Go decision: the Python-version items apply to tooling only, which runs on 3.12; no 3.10 install is needed. Committed results and traces are produced by go1.26.3 | main session |
| A pattern folder is `package main` (so `go run ./patterns/<id>` works) and Go cannot import a `main` package, so `cmd/compare` and `cmd/trace` are drivers that run each pattern binary with a subcommand. The alternative (library package plus `patterns/<id>/run/`) was rejected to keep the one-line run command | plan author |
| m3: CI off by default, as on the hub; whether to enable it is an owner question | main session, following the owner's hub decision |
| ISBN: cite the paperback and ebook ISBNs from the author's page; the O'Reilly URL id is not used anywhere | main session |
| Scope: DDIA only until release 1; README's first line says "data-system design patterns, following DDIA 2e"; `references` already allows other sources later | plan author, under the owner's standing delegation |
| Apache-2.0; deny list = the hub's words through `~/.config/software-design-patterns/leak-words.txt`; README links between hub and this site after release 1 | carried over from the owner's hub decisions |
| Copy and cut hub code, no shared package | plan author; review agrees |
| Simulations take only `Uint64()` from the PCG source and bound it with the sim package's own integer helpers; `IntN`, `Shuffle` and `Perm` of `math/rand/v2` are not called, since their stability across Go releases is [unverified] | plan author |
| Every release-1 pattern gets a comparison (a run costs CPU seconds, not model calls) | plan author |
| Release-1 id changes: `tail_latency_percentiles` becomes `tail_latency_hedging`; `lsm_tree` is a cost comparison against an in-place B-tree; `b_tree_wal` is a safety comparison against a B-tree with no log | plan author (B1) |

## Design

### Reuse: copy and cut (tooling only)

Everything under `sim/`, `patterns/` and `cmd/` is new Go. For the Python and JS tooling, a shared package would mean refactoring `build.py` and `verify.py` while track 2 changes them in another
session. The README records the hub commit copied from (`0b0d3a4` per the review) and lists the copied files.

| Treatment | Files |
|---|---|
| Copy as is | `src/review.js`, `search.js`, `explain.js`, `diagram.js` with their tests; `src/style.css`; `notes.py`; `pattern_pages.py` |
| Copy and cut | `build.py`, `catalogue.py`, `explain.py` (learn prompt: "explain from the listed papers; do not quote the book"), `src/app.js`, `src/page.html`, `src/hero*.js`, `src/quiz.js` (concepts branch out), `src/player.js` (`sourceLine`, `tokensLine`, `actorLabel` out), `src/player_view.js`, `trace_files.py` (new step fields; `alternate_stages` deleted), `live.py` (becomes the example runner: `go run ./patterns/<id>` behind its runner interface), `new_pattern.py` (copies a Go skeleton), `Makefile`, `tests/helpers.py` |
| Rewrite | `verify.py` as a runner over `checks/<name>.py`, lifting hub functions per check; `diagram.py`, `diagram_check.py`; `compare_check.py` (reads `results.json`, re-runs `cmd/compare`), `src/compare.js`; `templates/pattern/` (Go files); `tests/test_build.py`, `tests/test_verify.py` on a new two-pattern fixture written first |
| Not carried | `record.py`, `compare_run.py`, `compare_load.py` (their jobs move to Go: `cmd/trace`, `cmd/compare`; arm descriptions reach the tooling through `results.json`), `harness/model.py`, `prices.json`, `cost.py`, `promptfoo_*.py`, `scripts/promptfoo.sh`, `data/`, `docs/video/`, `tests/fixtures/aag`, `requires_tools`, per-model result and trace files, `.github/workflows/verify.yml` (unless the owner enables CI) |

### Layout

```text
go.mod (go 1.26, no requires)  paths.json  catalogue.json  Makefile  AGENTS.md  README.md  LICENSE
sim/                world.go  queue.go  clock.go  net.go  faults.go  disk.go  rng.go  log.go  metrics.go  + _test.go
sim/patterncli/     Main(Pattern): no argument = example, `compare`, `trace <scenario>`
patterns/<id>/      pattern.json  main.go  example.go  example_test.go  compare.go  compare_test.go   (package main)
                    results.json  trace.json  trace-<scenario>.json
cmd/compare/        runs every pattern's `compare`, writes patterns/<id>/results.json
cmd/trace/          runs every pattern's `trace`, writes the trace files
cmd/simlint/        go/ast check of sim/ and patterns/ (see Determinism)
checks/<name>.py    one check per file; verify.py runs them and prints one line each
build.py  verify.py  catalogue.py  ...  notes/  src/  docs/ (generated, committed)  tests/  scripts/page_check.mjs
```

Python tooling reaches subprocesses (the `go` commands), the filesystem and the clock through interfaces it
declares (the hub's runner and `SystemClock` shape), with fakes in unit tests. `cmd/compare` and `cmd/trace`
reach the pattern binaries and the filesystem the same way. A learner needs only Go: `go run ./patterns/<id>`.

### Per-pattern contract (`pattern.json`)

Carried from the hub: `id`, `title`, `aliases`, `canonical`, `summary`, `problem`, `flow`, `use_when`, `not_for`,
`cost`, `confused_with`, `requires`, `path`, `references`, `checks`, `pitch`, `reviewed`, `example`, `diagram`.

| Field | Rule |
|---|---|
| `lanes` | ordered participants, each `{name, kind}` with kind `client, node, storage, network, person` |
| `breaks_when` | one line: the fault or load under which the system fails without the pattern |
| `origin` | `{title, authors, year, url}`: the earliest public paper or system describing the technique; the example implements that published form (see Legal hygiene) |
| `references` | at least one freely readable primary source (paper, vendor doc, post). The book reference is optional until `chapter_checked` exists; its form is fixed: `Designing Data-Intensive Applications, 1st ed., ch. N: <title>` (N 1-12) or `..., 2nd ed., ch. N: <title>` (N 1-14), one reference per edition; URL = the author's book page |
| `chapters` | list of chapter numbers; rendered only when `chapter_checked` is valid |
| `reviewed` `{by, date}` | the mechanism, example and comparison were read end to end; delegable as on the hub |
| `chapter_checked` `{by, date, edition, hash}` (one per edition checked) | owner only, never delegated, written by `make stamp-chapter P=<id>`; `hash` covers `chapters` and the book reference, so an edit to either voids it. Without it the page shows no chapter and Coverage groups the pattern by path |
| `overlap_checked` `{date, hash}` or `owner_read` `{by, date, hash}` | see Copyright; `hash` covers the pattern's prose |
| Word caps | `summary` 60; `problem`, `cost`, `use_when`, `not_for`, `breaks_when` 80 each (keeps pages short; not a copyright control) |

`catalogue.json` planned rows follow the same rule: a row's chapter is published only once the owner stamps the
catalogue (`chapter_checked` with a hash over the id-to-chapters map).

### Simulation harness

```text
patterns/<id>/example.go  --declares-->  the interfaces it needs (Net, Clock, Disk, Log)
     | Run(w, ...)                           ^ satisfied by
     v                                       |
sim.NewWorld(seed, faults)  -->  one queue ordered by (virtual ms, sequence number); handlers run one at a time
     +--> w.Stream(name): PCG seeded with (seed, 64-bit hash of name); one stream per purpose
     +--> w.Log: send, deliver, drop, timer, disk op, fault start/end, client result, Mark(tag)
     +--> w.Metrics: int64 counters
```

| Name | Contract |
|---|---|
| `sim/rng.go` | wraps `rand.NewPCG`; exposes `Below(n)`, `Pick`, `Shuffle` built on `Uint64()` only |
| Streams | `net-delay`, `net-drop`, `workload`, `faults`, `disk`; a new fault kind or disk event draws from its own stream, so existing recordings do not shift |
| `Net.Send(from, to string, msg any)` | plain-data message, delivered after a drawn delay unless a fault drops it |
| `Clock.Now() int64`, `Clock.After(ms int64, fn func())` | virtual integer ms; a node's reading may be skewed |
| `Disk.Write(page int, data []byte)`, `.Read(page)`, `.Sync()` | each op advances virtual time by a fixed integer cost and counts pages and bytes |
| A simulated node | a struct with message and timer handler methods called by the queue; "concurrent" clients are interleaved events, never goroutines |
| Faults | `partition(a, b, t0, t1)`; `drop(link, t0, t1, per_thousand)`; `delay(link, t0, t1, lo, hi)`; `crash(node, t0, t1)` (memory lost); `pause(node, t0, t1)` (state kept, time lost); `skew(node, ms)`; `crash_after(node, n_disk_ops)` |
| Unsynced writes on a crash | a subset drawn from the `disk` stream survives; optionally the last surviving page is torn (first half written) |
| `w.Log.Mark(tag)` | a stable name the example emits at a stage boundary; diagrams and the player map stages by tag |

Determinism rules:

| Rule | Enforced by |
|---|---|
| No concurrency or real time: no `go` statement, channel type, `select`, or import of `sync`, `sync/atomic`, `time`, `context` in `sim/` and `patterns/` | `cmd/simlint` (go/ast), run by verify |
| One source of randomness: no import of `math/rand` (v1), `crypto/rand`, `hash/maphash`; `math/rand/v2` imported only in `sim/rng.go` | `cmd/simlint` |
| Integers only in clock, metrics, results and traces (ms, bytes, counts, parts per thousand): no `float32`, `float64`, float literal or `math` import | `cmd/simlint` |
| No outside I/O: no `net`, `net/http`, `os/exec` in `sim/` and `patterns/`; `os` only in `main.go` | `cmd/simlint` |
| A map is iterated only through `sim.SortedKeys` (Go randomises map order on every `range`) | `cmd/simlint` type-checks `sim/` and `patterns/` with `go/types` and rejects any `range` whose operand is a map type outside `sim.SortedKeys` itself; the five identical runs stay as a second net |
| Committed `results.json` and `trace.json` come from go1.26.3 | verify regenerates both and requires byte equality |
| Harness changes are visible | a contract test pins the full event log of two fixed scenarios; `make regen` rewrites every result and trace in one commit whose diff is reviewed; the `sim` API freezes after PR 5 |

Other Go releases are untested. Integer-only arithmetic, `Uint64()`-only draws and `encoding/json` output from
structs (fixed field order) remove the causes of drift known to the plan author; that PCG's stream is the same
in every release is [unverified].

### Comparison contract (`patterns/<id>/compare.go`)

Go names; `go run ./cmd/compare` writes `results.json`, whose header carries `kind`, `without`, `with`,
`params` and the schedule distribution, so the Python tooling never parses Go.

| Name | `safety` kind | `cost` kind |
|---|---|---|
| `Kind`, `Without`, `With` | string constants | string constants |
| `Cases` | `[]Case{ID, Seed, ...}`, at least 20, including no-fault cases | one case per parameter combination and seed |
| `Schedule(rng, c)` | draws fault times and targets from a stated distribution; its parameters are written to `results.json` | not used |
| `Params` | not used | each tunable parameter with at least three swept values, listed on the page |
| `RunWithout(w, c)`, `RunWith(w, c)` | return an `Outcome` struct | return the metrics |
| Decision in code | `Correct(o, c) bool`: one invariant, the same function for both arms | `Claim(without, with, c) bool`: a stated bound |
| Shown beside the decision | `Progress(o)` = operations acknowledged of operations attempted, so a pass by doing nothing is visible | every metric for both arms at every swept value, including values where the pattern loses |
| `Metrics` | 1-4 `int64` metrics `{Name, Unit, Better}` | the same |

Rules: `Correct` and `Claim` never compare with a stored expected value; `compare_test.go` builds outcomes by
hand to show each rejects every kind of failure; ties are published; a `safety` table reports the no-fault
cases separately as the price paid when nothing goes wrong; the page says "N fault schedules drawn from
<distribution>". Size caps instead of time gates: at most 200,000 simulated events per case and 60 cases per
pattern; wall-clock seconds are printed as a warning only.

### Release 1: the 14 comparisons

Scenarios are this plan's own and are checked against the avoid list (Copyright) before writing. Chapter
numbers are [unverified].

| # | Id (ch) | Kind | Without, and why it fails or costs | With | Fault or sweep | Invariant or claim | Metrics |
|---|---|---|---|---|---|---|---|
| 1 | `tail_latency_hedging` (2) | cost | One request to each of k backends, wait for all: with 1 call in 100 slow, a 20-way fan-out meets a slow call in about 1 request in 5 | A second copy of a call is sent once it outlasts the usual p95 | k = 1, 5, 20; slow share 1, 10, 50 per thousand | p99 with <= half of p99 without when k >= 5; extra calls <= 100 per thousand | p50 and p99 virtual ms, backend calls |
| 2 | `normalised_vs_denormalised` (3) | cost | Order lines hold a product id; every page view pays one extra lookup per distinct product | The product name is copied into each order line | views per rename 10, 1,000, 100,000 | total storage ops lower with the copy at >= 1,000 views per rename and higher at 10 | reads per view, writes per rename, total ops |
| 3 | `lsm_tree` (4) | cost | B-tree updated in place with a log: each small random write rewrites a whole page and logs it | Memtable, sorted runs, compaction | page 4, 16 KB; memtable 64, 1,024 keys; value 32, 256 bytes | bytes written per byte stored lower with LSM at every swept point; pages read per lookup shown, and not claimed lower | disk bytes written per 1,000 stored, pages read per lookup |
| 4 | `b_tree_wal` (4) | safety | B-tree with no log: a crash between the two page writes of a split leaves a child no parent points to | Intent logged and synced before pages change; replay on recovery | `crash_after(n)` with n drawn per case; torn page in half the cases | every acknowledged key reads back and every page is reachable after recovery | disk bytes written, syncs |
| 5 | `schema_evolution` (5) | safety | Fields encoded by position: an old reader gives a new middle field's bytes to the next field, and an old writer drops the field on rewrite | Field tags, defaults, unknown fields kept on rewrite | rolling upgrade: reader and writer versions drawn per record | every reader decodes every field it knows correctly; a read-modify-write by old code keeps new fields | bytes per record |
| 6 | `single_leader_failover` (6) | safety | Leader acknowledges before any follower has the write; it crashes inside the replication lag and a follower is promoted without it | Acknowledge after one follower has it; promote the follower with the longest log | leader crash time and follower delays drawn per case | every acknowledged write is on the new leader | virtual ms per write, messages |
| 7 | `quorum_reads_writes` (6) | safety | Write to 1 of 3 replicas, read from 1: the read lands on a replica the write has not reached | Write to 2, read from 2, newest version wins | partitions and one crash drawn per case | a read that completes after an acknowledged write returns it or a newer one | messages per op, virtual ms per op |
| 8 | `consistent_hashing` (7) | cost | `hash mod N`: adding a node changes the remainder for almost every key | Hash ring with V points per node | N = 4, 16, 64; V = 1, 16, 128; K = 10,000 keys | on N to N+1: ring moves <= 2K/(N+1) keys when V >= 16; mod N moves >= K/2 | keys moved, largest node load per thousand of the mean |
| 9 | `snapshot_isolation` (8) | safety | Each read sees the latest commit: a stock move between two warehouses commits between a stocktake's two reads | Each transaction reads the versions current when it began | interleaving of moves and stocktakes drawn per case | every stocktake total equals a total that existed at some commit | versions stored, versions collected |
| 10 | `fencing_tokens` (9) | safety | A lease alone: a holder paused past expiry resumes and writes, since its own clock never told it | The lock service issues a rising token; storage rejects a token below the highest seen | `pause(holder)` longer than the lease in most cases | no write from an expired holder is applied after a newer holder's write | writes rejected, extra bytes per stored record |
| 11 | `leader_election_consensus` (10) | safety | A node that hears no leader names itself leader: both sides of a partition accept writes | Terms and a majority vote; lower-term messages are refused | 5 nodes split 2/3 or 1/4, times drawn per case | no two different values are committed at one log position | messages, virtual ms with no leader |
| 12 | `shuffle_sort_merge_join` (11) | cost | One worker compares every pair of records and holds a whole input in memory | Partition by key, sort each partition, merge | n = 100, 400, 1,600 per side; workers 1, 4, 16 | comparisons with <= 20 (n+m) log2(n+m); peak records per worker with <= 2 (n+m) / workers + largest key group; outputs equal | comparisons, peak records in memory per worker |
| 13 | `event_time_watermarks` (12) | safety | Windows by arrival time: an event from a lagging source is counted in a later window | Windows by event time, emitted when the watermark passes, with allowed lateness | per-link delay window on one source, drawn per case | each emitted count equals the true count for that window | virtual ms from window end to emit, peak events buffered |
| 14 | `end_to_end_idempotency` (13) | safety | Client retries after a timeout; the server applies every request, so a lost reply doubles the effect | A request id stored in the same atomic write as the effect; repeats return the stored reply | reply drops and a server crash after apply, drawn per case | the final value equals the sum of distinct client intents | messages, dedup entries stored |

### Trace and diagram

The diagram is new work, not a port: a sequence diagram with one column per lane, time downward, one arrow per
message (dashed when dropped), fault spans shaded on the lane, and stages as labelled horizontal bands.

| Item | Contract |
|---|---|
| Trace header | `{schema, source: "simulated", scenario, seed, example_sha256, stdout, outcome, steps, stages}` |
| Step | `{n, at, lane, name, to?, input?, output?, note?}`; `at` is virtual ms; `to` makes it an arrow |
| `flow` in `pattern.json` | ordered stages `{tag, label}`; each tag must be marked by the example |
| `stages` in a trace | per run: `{tag, first, last}` step numbers, derived from the marks at record time; a tag a run never reaches is absent |
| Scenario runs | `trace-<scenario>.json` (for example `no-fault`, `partition`), each with its own `stages`; no matching between runs |
| Player | lights the band of the current step and the arrow or lane cell of the step; "Scenario" toggle restarts on the chosen run |
| Recorder | `go run ./cmd/trace` runs `patterns/<id> trace <scenario>`, which prints the filtered `w.Log` as JSON; `example_sha256` covers the folder's `.go` files |
| Caps | 60 steps per trace (`example.trace_filter` names the event kinds kept), 2,000 characters per text, 40 KB per file, no absolute paths |
| Freshness | verify re-records every trace and requires byte equality |

### Paths and catalogue

Five paths; 48 planned ids; chapter placement [unverified]. Release-1 ids are in the table above.

| Path | Ch | Ids |
|---|---|---|
| Foundations | 1-2 | system_of_record_and_derived_data, storage_compute_separation, tail_latency_hedging, fan_out_on_write, load_shedding |
| Storage and encoding | 3-5 | normalised_vs_denormalised, event_sourcing, graph_traversal, lsm_tree, b_tree_wal, bloom_filter, column_storage, hash_index_log, schema_evolution, rolling_upgrade_compatibility |
| Replication and sharding | 6-7 | single_leader_failover, quorum_reads_writes, read_your_writes, monotonic_reads, version_vectors, crdt_merge, consistent_hashing, hash_vs_range_sharding, local_vs_global_index, request_routing |
| Transactions and consensus | 8-10 | snapshot_isolation, write_skew_serializable, lost_update_guard, two_phase_commit, atomic_wal_commit, fencing_tokens, timeout_failure_detection, idempotent_retries, logical_clocks, leader_election_consensus, linearizable_register, total_order_log, leases |
| Derived data | 11-13 | shuffle_sort_merge_join, skewed_join, immutable_rerunnable_output, event_time_watermarks, log_broker_offsets, change_data_capture, stream_table_join, end_to_end_idempotency, materialised_view_maintenance, uniqueness_via_log |

Chapter 14: 2-3 notes, no patterns. Expect 3-5 ids to merge or drop on review.

### Site

The hub's single page minus the evidence bands: hero, ledger, Patterns map with search, one unit per pattern
(explain, problem, sequence diagram with player, "With and without" table, use when / not for / cost / confused
with, references, questions, learn prompt), Choosing, Quiz, Review, Coverage, Measured, Notes; `docs/p/<id>.html`
per pattern; `docs/traces/<id>.js`. No external loads.

### Checks (`make verify`, one `checks/<name>.py` each)

```text
build --check   patterns complete   quiz schema   links and paths   catalogue   notes   anchors
no external loads   pattern pages   explain   diagrams (tags marked, lanes exist)
go              go vet ./...   go test ./...   go run ./cmd/simlint   (commands behind the runner interface)
examples        go run ./patterns/<id> matches example.expect; five runs of the built binary print the same bytes
comparisons     kind contract; go run ./cmd/compare output equals results.json, five times; event and case caps
traces          go run ./cmd/trace output equals each trace file, five times; schema and caps
stamps          reviewed present; chapter_checked and overlap/owner_read hashes current where present
format lint     book citation form; book-style numbering tokens; quoted spans; images; word caps
leak            whole tree against $DENY
complexity      no function over 25 decision points: Go counted by cmd/simlint over every package, Python by stdlib ast
unittest + node tooling tests and JS logic (sim and pattern tests run under go test)
```

### Copyright

The control is people: writing briefs that forbid book wording, the reviewer's read, and the owner's check.
The checks split into format lint, which cannot detect copying, and one gate that can.

| Check | What it is |
|---|---|
| Citation form matches the fixed form and the chapter table | format lint |
| No token of the book's numbering style (the word Figure, Table or Example followed by digits, a hyphen and digits) in `patterns/`, `notes/`, `docs/` and `README.md`; tests assemble the token at run time in a temp tree | format lint |
| No quoted span over 15 words; no blockquote in notes; no image but `og.png` | format lint |
| Overlap gate: `make overlap BOOK_TEXT=<owner's own plain-text copy>` normalises both sides (case, punctuation, hyphenation, line wraps), scans all prose (pattern fields, quiz text, notes, comments, docstrings, README, `docs/`) for any shared 8-word run, prints only file, line and a hash, and on a clean run writes `overlap_checked` into each pattern | release gate: release 1 fails without a current stamp on all 14 |
| If the owner has no text copy: `owner_read`, stamped by the owner after reading the pattern's prose beside the chapter | replaces the overlap stamp |
| Avoid list in `AGENTS.md`: the book's well-known illustrative scenarios, drawn up by the owner from their copy; every writing brief includes it | brief rule |

### Legal hygiene (owner request, 2026-12-03)

Not legal advice; these are the repo's own rules. A book is protected by copyright and its title and cover by
trademark; the techniques it explains are not the book's property, but a third party may hold a patent on a
specific technique.

| Concern | Rule | Enforced by |
|---|---|---|
| Copyright | the Copyright section above; implementations and prose are written from the cited primary sources, never with the book open | format lint, overlap gate or `owner_read`, review |
| Trademark | the book's title appears only inside a citation (a reference field or a citation line such as the README's Book table); no cover art, animal image or publisher logo; the repo name never uses the title | image ban (format lint); review |
| Affiliation | README has a line starting "Independent of the authors and O'Reilly"; every generated page under `docs/` has it in a visible element with `id="disclaimer"`; once `docs/` exists, `docs/index.html` must too | `checks/disclaimer.py` |
| Patents | each pattern implements the textbook form of the technique from its earliest public source, recorded as `origin` | `checks/patterns.py` requires `origin` (PR 2) |
| Recent techniques | a pattern whose `origin.year` is less than 20 years before the release date is listed in the notes repo (`patent-review.md`) for the owner's patent search before release; its page says it is an educational simulation of a published idea | release checklist (PR 11) |
| Sources the owner holds | chapter checks and the overlap scan use only a copy of the book the owner legitimately owns; no book file enters the repo | review; leak and image checks |

## Rules (go into `AGENTS.md` in PR 0)

- `chapter_checked` and `owner_read` are the owner's, or the main session's under an explicit owner delegation
  recorded in the stamp's `by`; the standing delegation for `reviewed` alone does not cover them.
- Mutation probes run on a copy of the tree or with `PYTHONDONTWRITEBYTECODE=1` (a stale `.pyc` once failed a
  clean hub tree).
- Edit a script only when no run of it is in progress.
- Kill only your own processes, by PID.
- A harness change that alters any recorded file goes through `make regen` in its own PR.

## Phases

One PR per row, `make verify PYTHON=python3.12` green before merge, squash merge, `HISTORY.md` and `STATUS.md`
in the notes repo updated in the same sitting. Sizes are estimates.

| PR | Work | Size | Exit bar |
|---|---|---|---|
| 0 Bootstrap | Prerequisite: owner's go to create the repo **private** (the chapter table is needed only before the first `chapter_checked` stamp, since nothing renders a chapter without one). Fresh history: `LICENSE`, `README.md`, `AGENTS.md`, `Makefile`, `go.mod`, this plan, `verify.py` runner with `checks/leak.py`, `checks/format_lint.py`, `checks/complexity.py`, `checks/go.py`, `cmd/simlint` with tests; notes repo `git init` | 16 files, 900 lines | green with `REQUIRE_DENY=1`; a planted deny word, a planted numbering token (built at run time) and a planted `go` statement in a temp `patterns/` each fail it |
| 1 Harness | `sim/` package with contract tests: ordering, each fault kind, unsynced-write model, stream independence (adding a draw on one stream leaves another's log unchanged), two pinned event logs | 18 files, 1,100 lines | `go vet`, `go test ./sim/...` and simlint pass; `go test -count=5` gives the same pinned logs |
| 2 First pattern | `patterns/quorum_reads_writes`: `pattern.json`, `main.go`, `example.go`, `example_test.go` (fakes of its own `Net` and `Clock`); `sim/patterncli`; example runner; `checks/examples.py`, `checks/patterns.py`, `checks/stamps.py`; `make stamp-chapter` | 12 files, 600 lines | on a fresh clone in an empty directory `go run ./patterns/quorum_reads_writes` matches `expect`, five runs identical |
| 3a Site core | New two-pattern test fixture; cut `build.py`, `catalogue.py`, `src/page.html`, `src/app.js`, `style.css`; site checks; `scripts/page_check.mjs` (plain node driving headless Chrome over its debugging port) | 15 files, 1,800 lines | `node scripts/page_check.mjs docs/index.html` reports no console error and no network request from `file://` |
| 3b Site rest, public | Quiz, review, search, Coverage, pattern pages, `paths.json`, `catalogue.json`; then, with the owner's go: flip the repo public, enable Pages | 14 files, 1,200 lines | page check passes; the Pages URL returns 200 and shows the pattern |
| 4 Comparison | `cmd/compare`, `patterncli` `compare`, `checks/comparisons.py`, `src/compare.js`, Measured band, `make compare`, `make regen`; quorum (`safety`) and `consistent_hashing` (`cost`) | 14 files, 1,100 lines | both tables on the page; one edited number in `results.json` fails verify; a mutated `Correct` and a mutated `Claim` fail their tests (probe on a copy) |
| 5 Storage harness use | `fencing_tokens` (needs `pause`), `b_tree_wal` (needs `crash_after`, torn page); harness API frozen at merge | 12 files, 900 lines | both `without` arms fail for the stated reason in a test that names it |
| 6a Recorder | `cmd/trace`, `patterncli` `trace`, `checks/traces.py`, `trace_files.py`, traces for the 4 written patterns | 8 files, 600 lines | changing an example without `make trace` fails verify |
| 6b Diagram | `diagram.py`, `diagram_check.py`, `src/diagram.js` (sequence diagram) | 6 files, 700 lines | the 4 diagrams render; page check passes |
| 6c Player | `player.js`, `player_view.js`, Scenario toggle with per-run stages | 5 files, 500 lines | page check steps through a partition run and a no-fault run and reads the lit band at each step |
| 6d Hero | landing hero playing one recorded run, `og.png` | 4 files, 300 lines | page check passes |
| 7 Storage and encoding | `lsm_tree`, `schema_evolution`, `normalised_vs_denormalised` | 3 patterns | per-pattern bar: example, trace, diagram, comparison, `reviewed` |
| 8 Replication and isolation | `single_leader_failover`, `snapshot_isolation` | 2 patterns | same |
| 9 Consensus | `leader_election_consensus` | 1 pattern | same; under the step and event caps |
| 10 Requirements and derived data | `tail_latency_hedging`, `shuffle_sort_merge_join`, `event_time_watermarks`, `end_to_end_idempotency` | 4 patterns | same; 14 written |
| 11 Release 1 | Notes band and chapter 14 notes, README numbers, `make new` template, `make overlap`; owner stamps | 10 files, 500 lines | the Done-when list holds |
| 12+ Release 2 | 3-4 patterns per PR by path | | per-pattern bar |

PRs 0 to 3a are reviewed on the private remote. Whether Pages can serve a private repo on the owner's plan is
[unverified], so the plan does not depend on it.

## Cost

Estimates, not measurements.

| Item | Spend |
|---|---|
| Model runs for content | none: comparisons and traces are CPU seconds |
| Agent work to release 1 | 17 PRs; pattern PRs from a brief to Sonnet (Codex above 80% weekly usage), at most 3-4 patterns per brief; one adversarial review round per PR |
| Release 2 | 34 patterns, about 10 PRs at the same rate |
| Owner time | chapter table (minutes); two go decisions (create private, flip public); 14 chapter stamps; one `make overlap` run, or 14 reads |
| GitHub | Pages only; no Actions minutes with CI off |

## Risks

| Risk | Mitigation |
|---|---|
| An explanation reproduces the book's wording or scenarios without quote marks | brief rule and avoid list; reviewer's read; the overlap gate or `owner_read` as a release gate |
| Chapter mapping wrong | nothing shows a chapter until the owner's hashed `chapter_checked` |
| A comparison rigged or vacuous | two kinds; progress beside `correct`; seeded fault schedules with recorded parameters; swept parameters with losing points shown; hand-built failure tests |
| A simulation read as a claim about real systems | the fixed sentence on every table; links to papers and Jepsen analyses |
| Results differ by Go release | integers only, `Uint64()`-only draws, JSON from structs; go1.26.3 is the reference and the README says other releases are untested |
| A goroutine, real clock or unsorted map slips into a simulation | `cmd/simlint` for all three (map `range` found by `go/types`); five identical runs as a second net |
| Three toolchains (Go, Python, node) for contributors | learners need only Go; `make verify` names a missing tool in its first line; rewriting the tooling in Go is question 6 |
| `package main` per pattern makes the drivers shell out to each pattern | one shared `patterncli`; if it proves awkward in PR 4, switch to a library package plus `run/` before more patterns exist |
| The owner's design standard's complexity hook covers Go and Python, but verify must not depend on it | the count is in `cmd/simlint` and `checks/complexity.py` |
| A harness change invalidates recorded content | per-purpose streams, pinned logs, tag-based stages, `make regen`, API freeze after PR 5 |
| Verify grows slow | event and case caps; seconds as a warning; split into `verify` and `verify-full` only if the owner asks |
| Sequence diagram is new work and may overrun | its own PR (6b) after traces exist; the page works without it |
| Consensus or isolation examples exceed the complexity limit | complexity check; helpers in a second module in the pattern folder |
| Copied hub code diverges | accepted for release 1; README names the hub commit and files |
| Something private reaches the public repo | fresh history, generic `DENY` default from the first commit, `REQUIRE_DENY=1`, private until 3b |
| Repo name promises more than DDIA | README's first line states the scope |

## Open questions (owner only)

| # | Question | Recommendation |
|---|---|---|
| 1 | 2nd edition: chapter titles for 2, 6, 7, 8, 11, 12, the parts and the ISBN, once you have a copy? | Not blocking: pages cite the 1st edition until then |
| 2 | Do you have a DRM-free plain-text copy for `make overlap`? | If yes, use it (it never enters the repo). If no, `owner_read` on the 14 before release 1 |
| 3 | Go to create the GitHub repo private now, and to flip it public at PR 3b? | Yes to both; public only once a working page exists |
| 4 | Enable CI here? It is off on the hub by your decision; whether hosted runners are free for this account is [unverified] | Leave off; local `make verify` is the gate |
| 5 | Who draws up the avoid list of the book's scenarios? | You, from your copy, in ten lines; agents cannot do it without the text |
| 6 | After release 1: rewrite the site tooling (`build.py`, `verify.py`, checks) in Go, for one toolchain? | Not while the hub's tooling is Python and still changing, since fixes copy across; revisit when release 1 ships |
