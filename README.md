<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="apps/web/public/brand/conn-logo-dark.svg">
    <img src="apps/web/public/brand/conn-logo-light.svg" alt="Conn" width="240">
  </picture>
</p>

# Conn

**Conn is a shared record of what every team is building, from plan to merge, for people and their coding agents.**

When people ship into the same codebase, each with its own agents, the hard part is everything between the teams: whose plan touches whose API, who agreed to what, and whether a change does what it promised. Today that is spread across tickets, chat threads, and pull-request comments, where the next person and the next agent never find it.

Conn keeps it in one place, at every stage of the lifecycle:

| Stage      | What Conn gives the team                                                                                                                                                                                                     |
| ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Plan**   | Objectives with acceptance criteria, imported from a Kiro spec, a Spec Kit feature, or a GitHub issue. Optional Blueprints split the work, and each person accepts their own part.                                           |
| **Build**  | Each person's agent publishes an _Intent_: the contracts, functions, and data it will change. Conn finds where work from different teams overlaps, a human decides how to settle it, and the discussion stays on the record. |
| **Verify** | The repository's own checks become evidence tied to a commit. `conn verify-pair` tests two teams' branches together before either one merges.                                                                                |
| **Review** | Every pull request gets a review packet that shows what the change set out to do, what it touched, what is proven, and which agreements it depends on.                                                                       |
| **Track**  | Conn Lab shows the whole Project live: a board derived from evidence, a map of where work meets, team-level trends, and updates sent to Slack or Discord.                                                                    |

People make the decisions, and agents can only propose. Conn doesn't launch agents, block work, or rank people.

## Run it locally

You need Go 1.27.4, Node.js 26.13.1, pnpm 12.21.0, and Docker.

1. Create a GitHub OAuth app (**Settings → Developer settings → OAuth Apps**). Tick **Enable Device Flow** and set the callback URL to `http://127.0.0.1:5173/v1/auth/github/web/callback`.
2. Copy `.env.example` to `.env` and fill in `CONN_GITHUB_CLIENT_ID` and `CONN_GITHUB_CLIENT_SECRET`.
3. Start everything:

   ```sh
   pnpm install --frozen-lockfile
   pnpm dev
   ```

   This starts PostgreSQL, applies migrations, and runs the server with **Conn Lab**, the web app, at **http://127.0.0.1:5173**. Sign in with GitHub, or press **Try the demo** to open a project that is already seeded with data ([walkthrough](docs/demo.md)).

4. Connect Kiro: open **Powers → Add Custom Power → Import power from a folder**, choose `powers/conn`, and ask the agent to _"Set up Conn in this workspace."_ It walks you through login and setup.

Run the checks with `pnpm check`.

## Using it in Kiro

Use the normal Kiro agent with these prompts:

| Prompt          | What it does                                                                                                                     |
| --------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `/conn-start`   | Picks the project, suggests claims for the files you plan to touch, publishes your Intent, and checks collisions before any edit |
| `/conn-sync`    | Pulls what changed since your last step                                                                                          |
| `/conn-resolve` | Shows a collision's context and lets the agent add a proposal, which never binds                                                 |
| `/conn-finish`  | Records the head commit, analyzes it, and runs your checks after asking                                                          |
| `/conn-review`  | Writes the review packet as a pull-request description                                                                           |

The power also installs workspace hooks. They warn before a write that touches a file another Intent claims, report new collisions on your next prompt, and never block anything. Collisions close only when a human decides, in Conn Lab, `conn app`, or `conn resolution decide`.

**Without the power**, register the MCP server yourself:

```powershell
go build -o conn.exe ./cmd/conn
kiro-cli mcp add --name conn --scope workspace --command (Resolve-Path .\conn.exe).Path --env "CONN_SERVER_URL=http://127.0.0.1:8080" --args mcp
.\conn.exe kiro integration install --scope workspace --root .   # steering + hooks; run "preview" first to see the changes
```

**Other MCP agents** use the same loop: `conn mcp config --client generic` prints the configuration, and `conn agents install` adds a Conn section to `AGENTS.md`.

## How we used Kiro

Conn was built with Kiro, and it runs inside Kiro.

**We defined the project by chatting with Kiro.** Conn started as a conversation in Kiro chat. We used Kiro's web tool to read the real documentation for MCP, Kiro hooks and powers, and GitHub Spec Kit, so we compared options against the docs and not against guesses. Three steering files keep every session on track:

- [`product.md`](.kiro/steering/product.md) has the feature test: _a feature belongs in Conn only if it reduces rework from concurrent changes, or reduces the time a human needs to trust an agent's change._
- [`tech.md`](.kiro/steering/tech.md) pins the stack.
- [`architecture-decisions.md`](.kiro/steering/architecture-decisions.md) makes Kiro stop at every new technical choice, compare two or three options, recommend one, and wait for us to pick. Each choice we accepted became a [decision record](docs/decisions/README.md).

**Every feature was a Kiro spec.** Each one went from `requirements.md` to `design.md` to `tasks.md`, and Kiro implemented the tasks one at a time. These are the 14 specs in [`.kiro/specs`](.kiro/specs), in delivery order:

| Spec                                   | What it built                                                                       |
| -------------------------------------- | ----------------------------------------------------------------------------------- |
| `conn-mvp-scaffold`                    | Monorepo, JSON Schema contracts, PostgreSQL                                         |
| `conn-cli-protocol-mvp`                | Projects, Objectives, Intents, the CLI and terminal app                             |
| `kiro-native-work-loop`                | The MCP server and the `/conn-*` prompts in Kiro                                    |
| `semantic-intent-radar`                | Claims, collisions, and the local TypeScript analyzer                               |
| `pre-edit-collision-warnings`          | Shared vocabulary, claim suggestions, and Kiro hooks that warn                      |
| `review-proof`                         | Evidence from local checks, commit trailers, and the review packet                  |
| `verification-ci-and-adoption`         | Testing two branches together, the pull-request check, and support for other agents |
| `kiro-power`                           | Conn packaged as a Kiro power                                                       |
| `speckit-coordination`                 | Collision warnings when a Spec Kit plan is written                                  |
| `web-lab-foundation`                   | Conn Lab: GitHub sign-in, project overview, live feed                               |
| `web-lab-board`                        | The board, stitch decisions, Stitch Map, and Pulse                                  |
| `web-lab-seance`                       | Discussion on each record, notifications, Slack and Discord bridges                 |
| `authenticated-browser-binding-review` | _Planned:_ agents ask a human for a decision in the browser                         |
| `ci-attested-evidence`                 | _Planned:_ evidence that CI attests                                                 |

## Docs

- [Architecture](docs/architecture.md): how the pieces fit together
- [Decisions](docs/decisions/README.md): what we chose and why
- [Code structure](docs/code-structure.md): where things live
- [Demo walkthrough](docs/demo.md): a 4-minute tour
- [Manual trials](docs/real-trial.md): tests that need real people

MIT licensed.
