# Demo walkthrough

A 4-minute tour of Conn on a seeded project with nine days of history. Everything in it is real derived state: the feed, the board, the map, notifications, and Pulse.

## Get in

Run `pnpm dev` (see the README), then choose one:

- **Try the demo** (easiest, no GitHub). Open http://127.0.0.1:5173 and press **Try the demo**. Each click creates a private copy of the project, and a **Demo guide** in the top bar walks you through the live steps. Set `CONN_DEMO=false` to hide the button.
- **Your own GitHub account.** Sign in to the Lab once, then run `pnpm demo:seed --owner <your-github-login>` and reload. Add `--member <login>` for co-presenters, and `--name "..."` for a fresh copy.

## The story

**Northwind Checkout**, a fictional shop: customers who press **Retry** after a timeout get charged twice. You own the project. Four fictional teammates (`@mara-stitch`, `@theo-volt`, `@priya-flask`, `@jun-graft`) work on it with Kiro and other agents. Their Intents collide on the `capturePayment` contract, the retry endpoint, and the `orders` table.

The board you start from:

| Lane       | Intent                                     | Why                                   |
| ---------- | ------------------------------------------ | ------------------------------------- |
| Stitching  | Retry-safe checkout endpoint, Retry button | Open stitch with a failing pair check |
| Charging   | Idempotency keys for payment capture       | 2 of 3 criteria passing               |
| Charging   | Keyset pagination for order history        | p95 benchmark failing                 |
| Assembling | Send each receipt once                     | No head commit yet                    |
| Buried     | Remove the legacy retry loop               | Released                              |

## The walkthrough

1. **Sign in.** _"Conn shows a team what their agents are about to change, where that work collides, and what is proven."_
2. **The Lab** (`g o`). Five Intents are in flight, and one stitch needs a human. Open **People** and add a judge by GitHub login.
3. **The Slab** (`g b`). Open **Idempotency keys**: "2 of 3 acceptance criteria passing." _"Every lane comes from evidence. Nobody can drag a card to done."_
4. **Stitches** (`g s`). Open **Retry-safe checkout endpoint ↔ Retry button**. It shows both sides, the agent's proposal labelled non-binding, the merge conflict from `conn verify-pair`, and the discussion. Drag it to **Resolved**, choose **Sequencing**, and add a one-line reason. _"The agent proposed. A human decided."_
5. **Blueprints** (`g w`). Accept your pending **Release gate** Charter. The Blueprint becomes active.
6. **It's alive!** Press **Land the last proof** in the Demo guide. With your own account, keep the Slab open and run `pnpm demo:alive --owner <login>`. The card flashes into **Alive**.
7. **Review packet.** Open that card, then the **Review packet** tab, and press **Copy Markdown**. _"This goes in the pull request."_
8. **Bell tower** (`g n`) and **Pulse** (`g p`). _"Conn coordinates work. It never ranks people."_

## If something is off

- **Nothing flashed:** the Slab must be open when the proof lands. Reload it and the card shows **Alive**.
- **"No one has signed in as @…":** sign in to the Lab once with that account first.
- **"Project name already exists":** pass `--name` with a new name.
- `go test ./internal/demo/` checks that the story still works.
