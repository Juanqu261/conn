# 0005: Warn before the edit, prove before the merge

**Decision**

- Conn's purpose: tell a coding agent, before it edits, when other in-progress work changes the same behavior, contract, or data, and give the reviewer proof of what each change intended, touched, and verified.
- Feature test: a feature belongs in Conn only if it reduces rework from concurrent changes, or reduces the time a human needs to trust an agent's change.
- Blueprints and Charters are optional. No warning or evidence depends on them.
- Hooks only warn and never block.
- Conn installs its own CI check instead of requiring a GitHub App.

**Why.** The first MVP centered on planning. Warnings came late, matched only identical strings, and hooks never ran before a write. Evidence was whatever the agent typed. This record resets the focus.

**Cost.** It replaced the earlier product steering, and the GitHub App is postponed.
