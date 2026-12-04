---
title: The right to erasure meets append-only logs and backups
date: 2026-12-04
related: atomic_wal_commit, lsm_tree
ref: Regulation (EU) 2016/679 (General Data Protection Regulation), Article 17 | https://eur-lex.europa.eu/eli/reg/2016/679/oj
---
Article 17 of the European data protection regulation gives a person the right to have their personal data erased without undue delay, when one of the listed grounds applies, for example when the data is no longer needed for its purpose or consent is withdrawn. The article also lists exceptions, so a request is not always a duty to delete everything.

Many storage designs on this site make deletion awkward on purpose. A write-ahead log is appended to and replayed after a crash. A log-structured tree writes a delete as a new marker and removes the old bytes only when a later compaction rewrites them. A backup is a copy that is meant to stay the same. Each design values history, and erasure asks the system to forget.

Three practical approaches come up.

- Keep personal data out of the log. Store an opaque key in the log and the personal fields in a table that can be edited in place.
- Encrypt each person's data under its own key and, to erase, destroy the key. Every copy of the ciphertext, in logs and backups, is then unreadable.
- Write down how long a backup lives and how a restore replays pending erasures before the data is used again.

Whether a given approach satisfies the regulation is a legal question for each system. The engineering question is narrower: where does each copy of the personal data live, and which of them can be changed.
