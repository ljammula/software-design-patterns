---
title: Collect only the data a purpose needs
date: 2026-12-04
related: schema_evolution
ref: Regulation (EU) 2016/679 (General Data Protection Regulation), Article 5(1)(c) | https://eur-lex.europa.eu/eli/reg/2016/679/oj
---
Every field a system stores is a field it must protect, migrate, back up and eventually delete. The cheapest field to look after is the one that was never collected.

The European data protection regulation turns this into a rule called data minimisation: personal data should be adequate for the purpose, relevant to it, and limited to what that purpose requires. The rule is about the purpose, not about the size of the table. A date of birth may be needed to check an age limit, while a full birth date may be more than the check needs: a yes or no answer would do.

A design habit follows from this.

- Write the purpose next to each field in the schema, in one line. A field with no purpose is a candidate for removal.
- Prefer the derived answer to the raw input when the answer is all that later steps use.
- Keep short-lived data in a store with a short life, so that deleting it is the default and keeping it is the decision.

Minimising also helps the patterns on this site. A smaller record is cheaper to copy to every replica, and a field that never existed never needs a schema migration or an erasure request.
