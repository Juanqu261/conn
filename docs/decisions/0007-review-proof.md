# 0007: Review proof

**Decision**

- The checks are listed in a committed `.conn/checks.json`. Only `conn evidence run <check>` runs them: no shell, a timeout, and no `CONN_` variables. Agents call it through their shell tool, so the normal permission prompt applies.
- A run becomes evidence labelled **"observed on the owner's machine"**. Only the hash of the output reaches Conn, and the log stays local.
- Commits name their Intent with a `Conn-Intent:` trailer. An optional Git hook adds it, and the hook never blocks a commit.
- The **review packet** is generated when asked and never stored. It stays under 60,000 characters and contains no source.

**Why.** Before this, evidence was whatever the agent typed, and reviewers had to rebuild the intent from the diff.

**Cost.** A local run isn't CI proof, and the owner can edit `checks.json`, so the packet flags that change. We rejected running checks from MCP tools, a hosted runner, signed attestations, and a GitHub App.
