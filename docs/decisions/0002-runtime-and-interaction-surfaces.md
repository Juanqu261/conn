# 0002: One binary, several surfaces

**Decision**

- One Go executable with modes: `conn` (CLI for scripts), `conn app` (terminal UI for humans, built with Bubble Tea), `conn mcp` (Kiro over stdio), and `conn server` (the backend).
- Kiro uses its normal agent. MCP tools and prompts are the core, and steering and hooks are optional extras.
- Updates are pulled by cursor when you act. Nothing polls in the background.
- Conn never edits MCP, hook, or agent configuration unless you run an explicit install command.

**Why.** Humans, scripts, and Kiro all get a fitting interface, without a sidecar process or a custom agent.

**Cost.** Kiro-specific files need upkeep. We rejected a custom Kiro agent and a web app on day one (it came later, in [0013](0013-web-application.md)).
