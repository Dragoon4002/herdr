# Lessons

## 2026-12-05 — language/stack rules are hard constraints
- Mistake: accepted TS backend (api, keeper) after Go worker died; user said Go first. Also node:fs in bun code, plain Bun.serve instead of Hono, filler comments.
- Rule: backend = Go (Rust ok). TS only where an SDK forces it (Bloxchain relayer). Any TS HTTP server = Hono. Bun runtime → Bun.file/Bun.write, never node:fs/node:path. When a worker fails, re-run it with same constraints; never swap stack to "keep it simple".
- Rule: comments only for non-obvious why. No restating code, no section banners.
