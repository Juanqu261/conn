# 0004: Few tests, each with a reason

**Decision.** Add a test only when it protects a named risk: a public contract, an authority rule, a collision state change, data integrity, a security check, one critical integration path, or a reproduced bug. There is no coverage-percentage target. Use manual trials only for what needs real people ([real-trial.md](../real-trial.md)).

**Why.** A fast suite that proves what matters is better than a big one that tests frameworks.

**Cost.** Reviewers have to reject tests that don't protect a named risk.
