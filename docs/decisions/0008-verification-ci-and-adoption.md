# 0008: Verification, CI, and other agents

**Decision**

- **Pair verification.** `conn verify-pair` merges two colliding branches in temporary worktrees, compares TypeScript errors, and runs the checks, read from the default branch. It asks before running anyone's code, and the result is advisory.
- **Pull-request check.** Conn writes a GitHub Actions workflow into your repository. It reports Intents, collisions, and packets, **never fails a pull request**, and never writes to Conn.
- **CI credential.** Only a Project owner can create one. Each is scoped to one repository, read-only, expires (90 days by default), and is stored as a hash.
- **Distribution.** CI builds Conn from a pinned source commit, which needs no release pipeline yet.
- **Adoption.** GitHub issue import keeps your token local. `conn agents install` adds a Conn section to `AGENTS.md` for any MCP agent. Insights cover the whole Project only and never single out people.

**Why.** Prove that colliding changes work together, show Conn on every pull request, and work beyond Kiro.

**Cost.** The backend must be reachable from runners over HTTPS, each run adds 1–2 minutes of build time, and pair verification runs teammates' code locally. We rejected a GitHub App, failing pull requests, and a hosted runner.
