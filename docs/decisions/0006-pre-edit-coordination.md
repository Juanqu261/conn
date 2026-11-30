# 0006: Collisions before code exists

**Decision**

- A **concept catalog** gives agents a shared vocabulary, built from Objective criteria and existing claims, with plain token matching and no AI model.
- **Claim suggestions** come from the files an agent plans to touch: exports become `changes` and imports become `consumes`. The agent declares the ones it chooses.
- The analyzer gets two modes. **Planned** runs before editing. **Observed** runs after editing, using read-only `git` against the base commit.
- **A human decision sets the collision state.** A decision stays in force across revisions until a new subject appears.
- **Kiro hooks are commands that only read and warn**, using exit code 1. They never block, and any failure is silent.

**Why.** Agents used different words for the same thing, so collisions rarely matched, and the analyzer ran only after the code was written. Now the producer and the consumer collide before either one edits.

**Cost.** The analyzer depends on read-only git, and hook behavior relies on Kiro's exit-code meaning. We rejected embeddings, a file-watching sidecar, and blocking hooks.
