# 0010: Spec Kit coordination

**Decision**

- A GitHub Spec Kit feature can become an Objective: each `**FR-NNN**` becomes an acceptance criterion keyed `fr-nnn`.
- Conn reads the Spec Kit files locally and extracts planned paths from `tasks.md` with fixed rules, not with the agent. `conn speckit check` previews collisions as soon as the task list exists.
- Conn exports a Spec Kit extension, which you install with `specify extension add --dev`. Conn never writes `.specify/`.
- The extension's hooks warn or ask, and they never stop Spec Kit.

**Why.** A task list names the files before any code exists, which is the cheapest moment to catch a collision. Spec Kit also reaches more than 40 agents besides Kiro.

**Cost.** Installing takes two commands. Agents other than Kiro don't get a warning at each write yet.
