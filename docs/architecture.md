# Architecture

Conn has two parts. A backend owns every record and every access check. Thin local tools (CLI, terminal app, Kiro, hooks, web app) talk to it over HTTPS and never become authorities themselves.

```text
Kiro ── stdio ── conn mcp ───┐
Kiro hooks ── conn hook ─────┤
conn CLI / conn app ─────────┼── HTTPS ── conn server (/v1 API) ── PostgreSQL
Browser (Conn Lab) ──────────┘                │
                                              └── live feed (SSE) ── Conn Lab tabs

conn mcp / CLI ── local TypeScript analyzer ── read-only git   (source never leaves the machine)
```

One Go executable provides every mode: `conn` (CLI), `conn app` (terminal UI), `conn mcp` (Kiro), `conn hook`, and `conn server` (backend plus the web app).

## The words Conn uses

| Term                 | Meaning                                                                                                  |
| -------------------- | -------------------------------------------------------------------------------------------------------- |
| Project              | A team's space and its access boundary, with owners and members.                                         |
| Objective            | A goal with acceptance criteria. Every piece of work points to one.                                      |
| Intent               | One agent's planned change: a summary plus _claims_.                                                     |
| Claim                | "This Intent changes, removes, produces, or consumes X." X is a function, contract, invariant, or table. |
| Collision ("stitch") | Two Intents with claims that overlap. It is advisory and never blocks.                                   |
| Proposal / Decision  | Agents propose how to settle a collision. Only a human decides.                                          |
| Evidence             | Proof for an acceptance criterion, such as a passing check at a commit.                                  |
| Review packet        | A one-page summary for the pull request, generated when asked and never stored.                          |
| Blueprint / Charter  | Optional planning. Each person accepts their own slice of the work.                                      |

## The work loop

1. **Before editing.** The agent runs `/conn-start`. Conn suggests claims for the files it plans to touch: exports become `changes` and imports become `consumes`. The agent publishes the Intent, and Conn checks it for collisions. If one Intent changes a contract that another consumes, the collision opens before anyone writes code.
2. **While working.** Kiro hooks warn when a write touches a file that another Intent claims, but the write still goes ahead. `/conn-sync` pulls new events by cursor, and nothing polls in the background.
3. **Settling a collision.** Agents can add proposals. A human records the decision in the web app, `conn app`, or the CLI:

   | Decision                                                          | Collision becomes |
   | ----------------------------------------------------------------- | ----------------- |
   | `false_positive`                                                  | dismissed         |
   | `dependency`, `sequencing`, `contract_agreement`, `accepted_risk` | resolved          |
   | anything else                                                     | under review      |

   A decision still applies after a later revision, unless that revision adds a subject the decision did not cover.

4. **Finishing.** `/conn-finish` records the head commit and runs observed analysis against the base. It then runs the checks from `.conn/checks.json`, after asking. The review packet shows intent, scope drift (declared compared with observed), evidence and whether it is stale, and collisions.
5. **Before merging.** `conn verify-pair` merges two colliding branches in temporary worktrees and runs the checks on the result. The GitHub Actions check posts Conn's findings on every pull request but never fails it.

## Conn Lab (the web app)

A React single-page app embedded in `conn server` and served from the same origin as the API.

- **Sign-in:** GitHub OAuth web flow. The browser session lives only in an `HttpOnly` cookie for up to 7 days. Every write must pass an exact `Origin` check and a CSRF header check.
- **Live:** committed events wake browser tabs through PostgreSQL `LISTEN/NOTIFY` and Server-Sent Events.
- **The board is derived, not dragged.** Conn assigns each Intent a lane (Assembling, Charging, Stitching, Alive, Buried) from its evidence and collisions. Nobody can drag a card to done.
- **What the browser can write:** stitch decisions (refused if anything changed after you looked), your own Charter, Projects and members, comments, your notifications, and Slack and Discord bridges.

## Rules that hold everywhere

- **Source code never leaves the machine.** The analyzer returns names and hashes only. Check output stays in a local log, and only its hash is sent.
- **Agents can't decide.** No MCP tool can approve, accept risk, change membership, or record a binding decision.
- **Hooks and CI only warn.** Neither one blocks a write or fails a pull request.
- **Credentials stay put.** CLI sessions live in the OS credential store. Analyzers, hooks, and check commands never receive a Conn token.
- **Conn never edits your agent's configuration.** It prints MCP configuration, and installers show a preview and refuse to overwrite files that differ.
- **No people metrics.** Insights are reported for the whole Project only.

## Not built yet

Blocking hooks, evidence that CI attests, a GitHub App, release binaries, hosted analysis, and languages other than TypeScript.

See [code structure](code-structure.md) and [decisions](decisions/README.md).
