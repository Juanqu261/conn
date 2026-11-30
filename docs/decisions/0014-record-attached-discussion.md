# 0014: Discussion on the record (the Séance) and outbound bridges

**Decision**

- **One thread per record:** an Objective, an Intent, a collision, or a Blueprint revision. There are no channels, no DMs, no presence, and no reactions used as votes.
- **Comments have no authority.** A comment never decides a collision or accepts a Charter. Decisions keep their own records.
- **Humans write in the browser, and agents only read.** `read_thread` returns a bounded thread with every comment labelled as data, not instructions.
- **The Bell tower** notifies you personally about mentions, replies, and changes to your own work. Only you can see your notifications.
- **Bridges send out only.** Slack and Discord webhooks are restricted to their exact hosts. URLs are encrypted with AES-256-GCM, retries happen after 1, 5, and 30 minutes, and a bridge pauses after 5 failures. Messages never include comment text.

**Why.** The reasoning behind a collision decision ("I'll keep the old signature until Friday") usually lives in Slack, where no later person or agent finds it. On the record, it stays where `/conn-resolve` and the reviewer already look.

**Cost.** Conn now stores human discussion and one encrypted secret per bridge, and the server runs a delivery worker. We rejected linking out to Slack, letting agents post, and a two-way Slack app.
