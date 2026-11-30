# 0003: Analyze code locally

**Decision.** Go runs the TypeScript analyzer as a short-lived local Node.js process, with bounded JSON in and out. The analyzer gets no Conn token and no database access. It returns names and hashes, never source. It pins TypeScript 5.7.3 for the compiler API.

**Why.** We get real claims about what code changes without uploading code and without running a background service.

**Cost.** Node.js starts on every run, and the repository holds two TypeScript versions. We rejected hosted analysis and a long-running sidecar.
