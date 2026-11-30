# Code structure

A Go monorepo with shared JSON Schema contracts and a few TypeScript packages.

## Where things live

| Path                                                   | What it is                                                                            |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------- |
| `cmd/conn`                                             | Entry point for the single executable                                                 |
| `internal/httpapi`                                     | The `/v1` API, browser sign-in, CSRF, and the live event stream                       |
| `internal/application`                                 | Business rules: authority, revisions, collisions, decisions, evidence, events         |
| `internal/postgres`, `internal/migrations`             | SQL and Goose migrations                                                              |
| `internal/protocol`                                    | Go records matching the JSON Schemas                                                  |
| `internal/cli`, `internal/tui`                         | The CLI (Cobra) and `conn app` (Bubble Tea)                                           |
| `internal/mcp`                                         | The Kiro and MCP server: tools, prompts, and project selection                        |
| `internal/hooks`, `internal/hookstate`                 | Kiro hooks that only warn, and their local state                                      |
| `internal/preedit`, `internal/analyzer`                | Claim suggestions and the TypeScript analyzer subprocess                              |
| `internal/review`, `internal/checkrun`                 | Review packet, scope drift, trailers, and local check runs                            |
| `internal/pairverify`                                  | `conn verify-pair`                                                                    |
| `internal/cicheck`, `internal/ciaddon`                 | The pull-request check and its workflow installer                                     |
| `internal/agentguide`                                  | The single source for Kiro steering, power skills, `AGENTS.md`, and Spec Kit commands |
| `internal/kiropower`, `internal/kirointegration`       | The Kiro power and the workspace steering and hooks                                   |
| `internal/speckit`, `internal/speckitext`              | Spec Kit parsing and the exported extension                                           |
| `internal/board`, `internal/notify`, `internal/bridge` | Board lanes, notifications, and Slack and Discord delivery                            |
| `internal/webui`                                       | Serves the embedded Conn Lab build                                                    |
| `internal/demo`                                        | The seeded demo story                                                                 |
| `apps/web`                                             | Conn Lab (React and Vite)                                                             |
| `packages/typescript-analyzer`                         | The TypeScript compiler-API analyzer                                                  |
| `packages/contracts`, `contracts/v1`                   | JSON Schema contracts and fixtures                                                    |
| `powers/conn`, `integrations/speckit/conn`             | Generated Kiro power and Spec Kit extension (committed)                               |
| `infra`                                                | Terraform for a Cloud Run and Neon demo deployment                                    |

## Dependency rules

```text
CLI / TUI / MCP / hooks ──> HTTP client ──> /v1 API ──> application ──> PostgreSQL
MCP / CLI ──> preedit ──> analyzer ──> Node.js ──> read-only git
```

1. JSON Schema defines every public document, and Go and TypeScript follow it.
2. Adapters (CLI, TUI, MCP, hooks) only parse, render, and transport. Rules live in `internal/application`.
3. Only `conn evidence run` and `conn verify-pair` execute check commands. MCP tools and hooks never do.
4. Hooks never write to the backend and never block.

## Commands

```text
pnpm dev           PostgreSQL + migrations + server + Conn Lab
pnpm check         lint, type-check, vet, and test everything
pnpm test          Node and Go tests
pnpm build         build Go and Node
pnpm db:stop       stop PostgreSQL (data is kept)
pnpm demo:seed     seed the demo for your GitHub account
```
