# Guided demo

The demo is one Project with nine days of believable history, so you can tell Conn's whole story in a few minutes, for judges or a recorded pitch, without staging anything by hand. Everything goes through the same application layer as the product, so the feed, the board, the Stitch Map, notifications, and Pulse all show real derived state.

Four moments are left for you to play live: adding a teammate, deciding a stitch, accepting your Charter, and the "It's alive!" flash.

There are two ways in:

- **Try the demo** on the sign-in page (no GitHub). Each click creates a fresh, private demo visitor who owns their own copy, and a **Demo guide** in the top bar walks through the live moments. This is the easiest path for judges.
- **Your own GitHub account**, seeded from the terminal with `conn-demo`. Use this when you present as yourself.

## The story

**Northwind Checkout** is a fictional shop. Customers who hit **Retry** after a timeout get charged twice. You own the Project and are accountable for the Objective. Four teammates work on it with coding agents, and Conn keeps their work from colliding.

| Cast           | Role                                                                  | Works with   |
| -------------- | --------------------------------------------------------------------- | ------------ |
| **you**        | Project owner, accountable for "Make checkout retries safe", reviewer | the Lab      |
| `@mara-stitch` | payments engineer                                                     | Kiro         |
| `@theo-volt`   | checkout API engineer                                                 | Kiro         |
| `@priya-flask` | web client engineer                                                   | an MCP agent |
| `@jun-graft`   | platform and performance engineer                                     | Kiro         |

The cast is fictional. Their GitHub user IDs are far above any real account, so the Lab shows generic avatars. The repository `github.com/example/northwind-checkout` does not exist, so don't click **View on GitHub** on camera.

What happened over the nine days:

| Day | What happened                                                                                                                                                                                                                                      | Where you see it                  |
| --- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------- |
| 1   | You create the Project, add the team, and publish two Objectives: **Make checkout retries safe** and **Order history that keeps up** (accountable: Jun).                                                                                           | Overview, Blueprints, Members     |
| 2   | Theo starts **Remove the legacy retry loop**. Mara starts **Idempotency keys for payment capture**.                                                                                                                                                | Feed                              |
| 3   | Theo publishes **Retry-safe checkout endpoint**, which consumes the `capturePayment` contract that Mara is changing. Conn opens a stitch before either of them merges.                                                                             | Stitch Map, Stitches              |
| 4   | Theo releases the legacy loop work (**Buried**). Support tickets add a third acceptance criterion, **receipt-once**, so the Objective moves to revision 2. Mara pushes a head commit and attaches local analysis.                                  | Board, Blueprints                 |
| 5   | Theo's agent proposes a contract. Mara and Theo discuss it in the stitch's Séance and mention you. You record a **binding contract agreement**.                                                                                                    | Stitch page, Bell tower           |
| 6   | Priya's MCP agent publishes **Retry button that keeps the original order**, which consumes Theo's new endpoint: a second stitch. Mara proves two of her three criteria. Jun publishes **Keyset pagination for order history** with local analysis. | Board (Charging), Specimen pages  |
| 7   | Mara starts **Send each receipt once**, which touches the `orders` table that Jun is also changing. Jun dismisses that stitch as a false positive with a reason. Jun's paging test passes and his p95 benchmark fails.                             | Stitch Map (faded edge), Evidence |
| 8   | Priya's agent proposes **sequencing**. Theo runs `conn verify-pair`: the branches conflict in `retryResponse.ts`. Both ask you to decide.                                                                                                          | Stitches (failing pair check)     |
| 9   | You propose a Blueprint with four Cell Charters. Mara, Theo, and Priya accept theirs, and yours (**Release gate**) waits for you. Priya asks you an open question on the Objective.                                                                | Blueprints, Bell tower            |

The board you start from:

| Lane       | Intent                                     | Why Conn put it there                                      |
| ---------- | ------------------------------------------ | ---------------------------------------------------------- |
| Stitching  | Retry-safe checkout endpoint, Retry button | One open stitch with a failing pair check                  |
| Charging   | Idempotency keys for payment capture       | 2 of 3 acceptance criteria passing; `receipt-once` missing |
| Charging   | Keyset pagination for order history        | The p95 benchmark is failing                               |
| Assembling | Send each receipt once                     | No head commit yet                                         |
| Buried     | Remove the legacy retry loop               | Released on day 4                                          |

## Set it up

You need the local stack from the README (`pnpm dev` and a GitHub OAuth app).

### Try the demo (in the Lab)

`pnpm dev` turns it on (`CONN_DEMO=true`). Open http://127.0.0.1:5173 signed out and press **Try the demo**. After about a second you're in **Northwind Checkout** as `@visitor-…`, and **Demo guide** in the top bar lists the four live moments. Each one ticks itself off from the Project's real state, and the last one, **Land the last proof**, opens the Slab and plays "It's alive!" for you. No terminal is needed.

Every click is a new visitor with their own copy, so judges never see or change each other's demo. To start over, sign out and press **Try the demo** again. Set `CONN_DEMO=false` in `.env` to hide the button.

On a hosted server the demo is off unless you set `CONN_DEMO=true` on `conn server`. Anyone who can open the Lab can then start a visitor without GitHub, up to 30 every 10 minutes. Turn it on only for the event.

### Your own account (terminal)

1. Run `pnpm dev`, open http://127.0.0.1:5173, and **sign in once** with the GitHub account you'll present from. The seed makes that account the owner, so it has to exist in Conn first.
2. In another terminal, run:

   ```powershell
   pnpm demo:seed --owner <your-github-login>
   ```

   To add judges or a co-presenter up front, have them sign in once, then add `--member <login>` for each. You can also add them live (beat 2). Add `--name "Another name"` for a fresh copy. Projects can't be deleted, so a new name is how you reset for another take.
3. Reload the Lab. **Northwind Checkout** opens.

To seed a hosted deployment, point the command at its database instead of `--dev`:

```powershell
$env:CONN_DATABASE_URL = "<the server's database URL>"
go run ./internal/cmd/conn-demo seed --owner <your-github-login>
```

## The walkthrough (about 4 minutes)

Lines in quotes are suggested narration. As a demo visitor, the **Demo guide** links to beats 2, 4, 5, and 6. With your own account, keep a terminal ready for beat 6.

1. **Sign in** (http://127.0.0.1:5173/sign-in). The page is the stitch backdrop, the logo, **Sign in with GitHub**, and **Try the demo**.
   "Conn shows a team what their agents are about to change, where that work collides, and what is proven."

2. **The Lab** (`g o`). Point at the live facts, the track, and the one next-step panel.
   "Five Intents in flight from four people and their agents. One stitch needs a human, and one change is a single proof away from ready."
   Open **People** (`g h`), type a judge's GitHub login, and press **Add member**. They see the Project the next time they open the Lab.

3. **The Slab** (`g b`). Walk the lanes from right to left. Open the **Idempotency keys** card: "2 of 3 acceptance criteria passing; missing `receipt-once`." Each card says which rule placed it, and nobody drags cards here.
   "Conn derives every lane from evidence. Nobody can drag a card to done."

4. **Stitch Map** (`g m`), then **Stitches** (`g s`). The map shows the resolved capture contract, the dismissed orders overlap, and one open edge with a failing marker. On Stitches, open the **Retry-safe checkout endpoint ↔ Retry button** stitch. Show both sides, Priya's agent proposal (labelled non-binding and agent-authored), the merge conflict from `conn verify-pair`, and the Séance where both engineers mention you.
   Drag the card to **Resolved** (or focus it and press `d`), choose **Sequencing**, write a one-line rationale, and confirm.
   "The agent proposed; a human decided. The decision is recorded with what I reviewed, and both engineers' agents see it on their next step."

5. **Blueprints** (`g w`). Open the pending **Release gate** Charter, read what accepting it activates, and accept it. With all four Charters accepted, the Blueprint revision becomes active.

6. **It's alive!** As a demo visitor, press **Land the last proof** in the Demo guide: it opens the Slab and lands the proof a moment later. With your own account, go back to **The Slab** (`g b`), keep it on screen, and in the terminal run:

   ```powershell
   pnpm demo:alive --owner <your-github-login>
   ```

   Mara's last proof (`receipt-once`) lands, and **Idempotency keys for payment capture** flashes into **Alive** with "Ready for review".
   "That flash means every acceptance criterion has passing evidence at the head commit. Conn checks that; nobody claims it."

7. **Specimen and review packet.** Open that card, then the **Review packet** tab, and press **Copy Markdown**.
   "This is what goes in the pull request: intent, claims, stitches and how they were decided, and the evidence."

8. **Bell tower** (`g n`) and **Pulse** (`g p`), briefly. The Bell tower holds your mentions and Priya's open question. Pulse charts the Project's history with no individual metrics.
   "Conn coordinates work. It never ranks people."

## If something is off

- _"No one has signed in to Conn as @… yet"_: sign in to the Lab once with that account, then run the command again.
- _"The owner already has a Project with this name"_: pass `--name` with a new name.
- _"Many demos started in the last few minutes"_: the server allows 30 demo starts every 10 minutes. Wait a moment.
- **Nothing flashes in beat 6:** the board has to be open when the proof lands. Reload the Slab and the card shows **Alive**. The flash plays only for live changes, never on page load.
- `internal/demo/demo_test.go` seeds the story and checks every lane and the live step, so `go test ./internal/demo/` tells you whether a product change broke this walkthrough.
