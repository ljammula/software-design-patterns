---
title: When automated decisions shape the data they learn from
date: 2026-12-04
ref: Runaway Feedback Loops in Predictive Policing, Ensign, Friedler, Neville, Scheidegger and Venkatasubramanian, 2018 | https://arxiv.org/abs/1706.09847
---
A model that is retrained on the records its own decisions produced can drift away from the world it was meant to describe. The decision decides where new records appear, and the new records become the next round of training data.

The paper above studies one case: patrols are sent to the places where the most incidents were recorded, so the places that get patrols record more incidents, so they get more patrols. The authors show, with a simple urn model, that the loop can keep sending attention to one place even when incidents are equally likely everywhere. They also describe a correction that weights each new record by how likely the system was to observe it.

For a data system the lesson is about what a log of outcomes can and cannot say.

- A record exists only where the decision let something be observed. The absence of a record is not the absence of an event.
- Store the decision and the chance of the decision beside the outcome, so that later training can correct for what was never looked at.
- Keep some choices random on purpose, so that every case keeps a nonzero chance of being observed.

None of this needs a special database. It needs the pipeline to keep what was decided, not only what happened.
