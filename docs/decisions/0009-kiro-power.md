# 0009: Conn as a Kiro power

**Decision**

- Conn ships as a Kiro power in `powers/conn/` (Agent Plugins format): the MCP server plus three skills (`conn-setup`, `conn-work-loop`, `conn-review-proof`).
- A power loads only when the conversation is about Conn, so **the steering and the hooks that warn stay as always-on workspace files**. `conn-setup` installs them after showing a preview and getting your confirmation.
- Users build `conn` from source, guided by `conn-setup`. The power never downloads a binary.
- One source (`internal/agentguide`) generates the skills, the Kiro steering, and the `AGENTS.md` section, so they never drift apart.

**Why.** Setup takes one step. And a warning that isn't loaded at the moment of the edit is worthless.

**Cost.** The first install is a source build. Keyword activation is approximate, which is why the hooks don't depend on it. Release binaries are the next step, and `go install` was rejected because it can't ship the analyzer.
