# Lessons

## 2026-12-05 — language/stack rules are hard constraints
- Mistake: accepted TS backend (api, keeper) after Go worker died; user said Go first. Also node:fs in bun code, plain Bun.serve instead of Hono, filler comments.
- Rule: backend = Go (Rust ok). TS only where an SDK forces it (Bloxchain relayer). Any TS HTTP server = Hono. Bun runtime → Bun.file/Bun.write, never node:fs/node:path. When a worker fails, re-run it with same constraints; never swap stack to "keep it simple".
- Rule: comments only for non-obvious why. No restating code, no section banners.
- Rule: agents must be built on an agent framework (TS: Mastra, Go: Google ADK Go). Never ship bare LLM SDK calls as "agents". Name the framework in the plan up front.
- Rule: LLM provider-agnostic (OpenAI-compatible LLM_BASE_URL/LLM_API_KEY/LLM_MODEL). Never hard-wire one vendor SDK.

## 2026-12-05 — UI ownership
- User builds the UI. Backend work must not depend on client changes; keep API backwards compatible and documented (docs/api.md). Don't spend effort polishing apps/client.
