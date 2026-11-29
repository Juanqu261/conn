# Accepted decisions

Conn keeps twelve concise architecture records. New implementation-language, framework, persistence, deployment, UI, or authority choices require another accepted record before code depends on them.

| Record                                                   | Scope                                                                                                                                          |
| -------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| [0001](0001-product-model-and-human-authority.md)        | One Blueprint per Objective, immutable revision-scoped Claims, agent limits, and authenticated browser review for future binding actions.      |
| [0002](0002-runtime-and-interaction-surfaces.md)         | One executable, CLI/TUI boundaries, Kiro tools and prompts, optional integration files, and pull-by-cursor synchronization.                    |
| [0003](0003-local-typescript-analysis.md)                | Bounded credential-free Node.js analysis with TypeScript 5.7.3 inside the analyzer package.                                                    |
| [0004](0004-minimal-fundamental-testing.md)              | A small suite focused on public contracts, authority, persistence, security, and critical integration paths.                                   |
| [0005](0005-collision-warnings-and-review-proof-core.md) | Collision warnings and review proof as the product core, optional Blueprints and Charters, warn-only hooks, and a Conn-installed CI add-on.    |
| [0006](0006-pre-edit-coordination.md)                    | Declared pre-edit claims, planned and observed analysis with read-only Git, decision-driven collision states, and warn-only command hooks.     |
| [0007](0007-review-proof.md)                             | CLI-run checks, labelled local observations, same-Human evidence, `Conn-Intent` trailers with an explicit Git hook, and the review packet.     |
| [0008](0008-verification-ci-and-adoption.md)             | Conn-installed report-only CI check, owner-created CI credential, build-from-source CI distribution, pair verification, and `mcp` clients.     |
| [0009](0009-kiro-power.md)                               | The Conn Kiro power in the Agent Plugins format, on-demand power with always-on workspace hooks, and `conn` built from source for power users. |
| [0010](0010-speckit-coordination.md)                     | Spec Kit features as an Objective source, deterministic path extraction, plan-time collision checks, and an exported Spec Kit extension.       |
| [0013](0013-web-application.md)                          | Conn Lab: embedded React SPA, the 60/30/10 Lab palette, GitHub web-flow browser sessions with CSRF, same-origin serving, and SSE live updates. |
| [0014](0014-record-attached-discussion.md)               | Record-attached discussion without authority, the Bell tower, outbound-only encrypted Slack and Discord bridges, and read-only agent access.   |

The accepted technical baseline remains Go 1.27.4, Node.js 26.13.1, pnpm 12.21.0, JSON Schema Draft 2020-12, Go `net/http`, pgx, handwritten SQL, Goose, PostgreSQL 18.7, UUIDv7 identities, integer revisions, Project event cursors, OS credential storage, and opaque 30-day Conn sessions.
