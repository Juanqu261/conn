# Decisions

Each record answers three questions: what we chose, why we chose it, and what it costs. Kiro's steering ([`architecture-decisions.md`](../../.kiro/steering/architecture-decisions.md)) does not let new technology into the code until a record here accepts it.

| #                                                        | Decision in one line                                                                               |
| -------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| [0001](0001-product-model-and-human-authority.md)        | Humans make binding decisions and agents only propose. One plan per goal.                          |
| [0002](0002-runtime-and-interaction-surfaces.md)         | One Go binary: CLI, terminal app, Kiro MCP server, and backend.                                    |
| [0003](0003-local-typescript-analysis.md)                | Code is analyzed locally, and source never leaves the machine.                                     |
| [0004](0004-minimal-fundamental-testing.md)              | Write few tests, each one protecting a named risk.                                                 |
| [0005](0005-collision-warnings-and-review-proof-core.md) | The product is "warn before the edit, prove before the merge." Planning is optional.               |
| [0006](0006-pre-edit-coordination.md)                    | Shared vocabulary and claim suggestions, so collisions open before code exists.                    |
| [0007](0007-review-proof.md)                             | Local check runs become labelled evidence, and the review packet goes in the pull request.         |
| [0008](0008-verification-ci-and-adoption.md)             | Test colliding branches together, add a report-only pull-request check, and support any MCP agent. |
| [0009](0009-kiro-power.md)                               | Ship Conn as a Kiro power, with hooks that warn kept always on.                                    |
| [0010](0010-speckit-coordination.md)                     | Spec Kit plans trigger collision warnings before implementation starts.                            |
| [0013](0013-web-application.md)                          | Conn Lab: a React app embedded in the server, with cookie sessions and a live feed.                |
| [0014](0014-record-attached-discussion.md)               | Discussion lives on the record, has no authority, and bridges to Slack and Discord go out only.    |

Records 0011 and 0012 are reserved for planned work (CI-attested evidence, claims for languages other than TypeScript).

**Base stack:** Go 1.27.4, Node.js 26.13.1, pnpm 12.21.0, PostgreSQL 18.7 (pgx, handwritten SQL, Goose), JSON Schema 2020-12 contracts, UUIDv7 IDs, and sessions kept in the OS credential store.
