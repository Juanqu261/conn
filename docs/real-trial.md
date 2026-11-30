# Manual trials

Automated tests cover the contracts and rules (`pnpm check`). These trials cover what only real people can prove: separate GitHub accounts, live Kiro sessions, and a reviewer who never saw the agent work. Record only what you observed, never what you expected. Never record tokens, OAuth codes, prompts, or source.

| Trial                | Proves                                                                      | People | Status  |
| -------------------- | --------------------------------------------------------------------------- | ------ | ------- |
| Three-session Kiro   | The full work loop runs from Kiro, and no agent can make a binding decision | 3      | pending |
| Two-session pre-edit | A collision warning arrives before the second agent edits                   | 2      | pending |
| Review proof         | A reviewer can trust a pull request from the review packet alone            | 2      | pending |
| Verification and CI  | Pair verification and the pull-request check work on GitHub                 | 2      | pending |
| Kiro power           | One power install leads to a working setup without the README               | 1–2    | pending |
| Spec Kit             | Collisions appear when the task list is written, across agents              | 2      | pending |

## Setup

1. Give each participant their own OS account, which means their own credential store and Kiro session. Build once and share the build:

   ```powershell
   pnpm install --frozen-lockfile; pnpm build
   go build -o conn.exe ./cmd/conn
   .\conn.exe server
   ```

2. Each participant runs `conn login`, `conn whoami`, and `conn doctor`. Every participant must show a different GitHub login.
3. Run the trials in table order. Each later trial reuses the project and repository from the one before it. For the pre-edit trial, push the repository made from `fixtures/pre-edit-two-sessions` to GitHub.

## Three-session Kiro

Owner A and members B and C. A creates the project, an Objective with three acceptance criteria, and a Blueprint with one Charter per person, and each person accepts their own. Then, all inside Kiro:

- `/conn-start` in each session. A and B declare the same invariant, and exactly one collision opens. C's claim opens none.
- `/conn-sync`: all sessions reach the same cursor, and nothing polls.
- `analyze_intent` with a secret marker in an uncommitted file. The marker never appears in Conn.
- B proposes a sequencing resolution. It stays non-binding, and no MCP tool can make it binding.
- `/conn-finish` and `/conn-handoff`. The handoffs are bounded and contain no source.

**Pass:** three distinct people, no impersonation, no binding action through MCP, and no source or tokens anywhere in Conn.

## Two-session pre-edit

1. A runs `/conn-start` for `src/payments/retry.ts`. Conn suggests `changes` on `shouldRetryCharge`.
2. B runs `/conn-start` for `src/orders/checkout.ts`. Conn suggests `consumes` on the same contract, and the collisions are listed **before B writes**.
3. B asks the agent to edit the file. The hook warns, and the write still happens.
4. A's next prompt reports the new collisions once.
5. B dismisses one collision as a member. Only a non-binding dismissal is allowed. It stays dismissed after B revises the Intent.

**Pass:** the warning arrives before the edit, and Kiro shows the hook's exit code 1 as a warning, not a block.

## Review proof

1. A installs the Git hook (`conn git-hook install`), makes a change plus one undeclared change, and commits. The commit carries `Conn-Intent:` exactly once.
2. `/conn-finish` runs `conn evidence run retry-tests` after asking, and the evidence is attached as observed.
3. A commits again so the evidence goes stale, and edits `.conn/checks.json`.
4. `/conn-review` writes `review.md`, then `gh pr create --body-file review.md`.
5. B reviews the pull request from the description alone.

**Pass:** the packet shows the undeclared change as drift, stale evidence, and the changed checks file. Record every question B still had.

## Verification and CI

1. Expose the server over HTTPS (for example with `cloudflared tunnel`). Then run `conn ci install --comment`, `conn ci credential create --github-secret <repo>`, and `gh variable set CONN_SERVER_URL`.
2. Open pull requests and confirm Conn's comment shows: the named Intent with its packet, unregistered work with a previewed collision, a borrowed trailer flagged, a fork skipped, and a revoked credential reported. **The check passes in every case.**
3. Make two branches that each pass alone but break together. `conn verify-pair <collision-id> --fetch` reports `failing` with the new TypeScript diagnostic, and the collision state does not change.
4. Import a GitHub issue (`conn start owner/repo#n`), connect another MCP client (`conn mcp config --client generic`, so it records as `mcp`), and run `conn insights`, which shows no people.

## Kiro power

On a clean machine account, once in Kiro IDE and once in Kiro CLI v3:

1. Install the power from the repository URL and ask _"Set up Conn in this workspace."_
2. Each step previews before it writes, and you approve the device code yourself.
3. `conn doctor` shows the session, hooks, and Git hook. Time how long it takes to reach the first `/conn-start`.
4. With the power inactive, edit a file that another person claims. The workspace hook still warns.

Then submit the power at https://kiro.dev/powers/submit/.

## Spec Kit

A plans in Kiro from a Kiro spec. B plans with Spec Kit in another agent, such as Claude Code, after running `conn speckit extension export` and `specify extension add --dev`.

1. After `/speckit-tasks`, the `after_tasks` hook reports the collision with A's Intent **before any code exists**.
2. `/speckit-implement` publishes B's Intent after asking, and implementation goes on.
3. A's Kiro hooks warn about B's work. Changing B's task list revises B's Intent and doesn't create a second one.
4. `after_implement` produces a packet showing `fr-` requirements with evidence, labelled as coming from Spec Kit.

**Pass:** the agent never makes a human decision. Capture sanitized hook payloads from the other agent if you can.

## Automated baseline

The milestone scenarios run with the dev database up (`pnpm db:start`). Confirm that none of them is skipped:

```powershell
go test ./cmd/conn -run 'TestMCPStdio|TestPreEditTwoSessions|TestReviewProofMilestone|TestCommitTrailerHook|TestPairVerificationMilestone|TestCICredentialAndPullRequestCheck|TestGitHubIssueImportAndStart|TestSpecKitPlanTimeCollision' -count=1
go test ./internal/mcp -run TestParticipantWorkLoopEndToEnd -count=1
```
