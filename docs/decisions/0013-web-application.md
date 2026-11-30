# 0013: Conn Lab, the web app

**Decision**

| Question     | Chosen                                                                                               | Rejected                                              |
| ------------ | ---------------------------------------------------------------------------------------------------- | ----------------------------------------------------- |
| UI           | React + TypeScript SPA built by Vite and embedded in `conn server` (same origin)                     | Next.js as a second service, htmx                     |
| Styling      | Plain CSS tokens, 60/30/10 palette (Crypt / Formaldehyde / Voltage), WCAG AA, no third-party scripts | A utility CSS framework                               |
| Sign-in      | GitHub OAuth web flow (PKCE) with a 7-day `HttpOnly` cookie, kept separate from CLI tokens           | Device flow in the browser, a token in `localStorage` |
| Write safety | Exact `Origin` check plus a CSRF header on every write                                               | —                                                     |
| Live updates | Server-Sent Events woken by PostgreSQL `LISTEN/NOTIFY`                                               | Polling, WebSockets                                   |
| Board, map   | `@dnd-kit/core`, `cytoscape`, and plain SVG charts                                                   | `react-dnd`, React Flow, a chart library              |

**What the browser may write:** stitch decisions (refused if anything changed after you looked), your own Charter, creating Projects and adding members by GitHub login, and the discussion features from [0014](0014-record-attached-discussion.md). **Try the demo** (`CONN_DEMO=true`, on under `pnpm dev`) creates a fresh visitor with their own seeded Project and grants no extra authority.

**Why.** The team sees the Project live with no install, and binding human decisions get the authenticated page that [0001](0001-product-model-and-human-authority.md) requires.

**Cost.** A web build step, and server operators must configure a GitHub client secret and a callback URL.
