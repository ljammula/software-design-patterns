PYTHON ?= python3.12
DENY ?= $(HOME)/.config/software-design-patterns/leak-words.txt
export DENY
export REQUIRE_GO = 1

.PHONY: verify stamp-chapter overlap readme new build compare trace page-check
verify:
	@rc=0; \
	$(PYTHON) verify.py || rc=1; \
	$(PYTHON) -m unittest discover -s tests || rc=1; \
	node --test src/*.test.js || rc=1; \
	exit $$rc

# Owner, or the main session under an explicit owner delegation: make stamp-chapter P=<id> EDITION=<1|2> BY=<name>
stamp-chapter:
	$(PYTHON) stamp.py "$(P)" "$(EDITION)" "$(BY)"

# The owner's own plain-text copy of the book, kept OUTSIDE this repo:
#   make overlap BOOK_TEXT=<path>                          scan only
#   make overlap BOOK_TEXT=<path> STAMP=1 SOURCE=<label>   on a clean scan, write overlap_checked into every pattern
overlap:
	$(PYTHON) overlap.py "$(BOOK_TEXT)" $(if $(STAMP),--stamp --source "$(SOURCE)")

# make new P=<id>: copy the pattern skeleton to patterns/<id>/ and mark it written in catalogue.json
new:
	$(PYTHON) new_pattern.py "$(P)"

# Rewrites the patterns table in README.md from the results files (verify fails when it is stale)
readme:
	$(PYTHON) readme_table.py

build:
	$(PYTHON) build.py

# Rewrites patterns/<id>/results.json for every pattern with a compare.go
compare:
	go run ./cmd/compare

# Rewrites patterns/<id>/trace-<scenario>.json for every pattern with a trace.go
trace:
	go run ./cmd/trace

# Needs Chrome (override with CHROME=...); not part of verify. Flags and step files: scripts/page_check.mjs, scripts/checks/
page-check:
	node scripts/page_check.mjs docs/index.html
	node scripts/page_check.mjs docs/index.html --steps scripts/checks/review.json
	node scripts/page_check.mjs docs/index.html --steps scripts/checks/session.json
	node scripts/page_check.mjs docs/index.html --no-js --steps scripts/checks/index-nojs.json
	node scripts/page_check.mjs docs/index.html --steps scripts/checks/coverage.json
	node scripts/page_check.mjs docs/index.html --steps scripts/checks/notes.json
	node scripts/page_check.mjs docs/index.html --no-js --steps scripts/checks/notes.json
	node scripts/page_check.mjs docs/index.html --width 390 --steps scripts/checks/coverage-narrow.json
	node scripts/page_check.mjs docs/index.html --width 390 --steps scripts/checks/mobile.json
	node scripts/page_check.mjs docs/index.html --steps scripts/checks/search.json
	node scripts/page_check.mjs docs/index.html --steps scripts/checks/old-link-redirect.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --steps scripts/checks/predict.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --reduced-motion --steps scripts/checks/predict.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --steps scripts/checks/progress.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --steps scripts/checks/levels.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --width 390 --steps scripts/checks/levels-narrow.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --steps scripts/checks/compare.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --steps scripts/checks/player.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --width 390 --steps scripts/checks/player-narrow.json
	for f in docs/p/*.html; do node scripts/page_check.mjs "$$f" --steps scripts/checks/pattern-page.json || exit 1; done
	for f in docs/p/*.html; do node scripts/page_check.mjs "$$f" --steps scripts/checks/path-nav.json || exit 1; done
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --steps scripts/checks/pattern-flow.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --no-js --steps scripts/checks/pattern-nojs.json
	node scripts/page_check.mjs docs/p/quorum_reads_writes.html --width 390 --steps scripts/checks/path-nav-quorum.json
	node scripts/page_check.mjs docs/p/lsm_tree.html --width 390 --steps scripts/checks/mobile-page.json
	node scripts/page_check.mjs docs/p/lsm_tree.html --width 375 --steps scripts/checks/narrow-375.json
