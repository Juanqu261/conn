# 0001: Humans decide, agents propose

**Decision**

- A Project is the access boundary, with two roles: owner and member.
- Each Objective has at most one Blueprint (plan). Changing the plan makes a new revision, and that revision becomes active only after every assigned person accepts their own Charter.
- Claims can't be edited. Each one belongs to exactly one Intent revision.
- Agents can manage their own Intents, attach evidence, and propose. They can never approve, accept risk, change membership, or record a binding decision.
- Binding decisions happen in an authenticated browser page, or in `conn app` and the CLI.

**Why.** Each goal needs one unambiguous plan. Any past collision has to be explainable from the exact claims behind it. And there has to be a hard line that an agent can't cross.

**Cost.** Building a browser review page is extra work. We rejected parallel plans, editable claims, and letting agent tool calls carry binding decisions.
