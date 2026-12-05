# A2A spike

- Chose `@a2a-js/sdk` 1.3 (official, A2A spec v1.0, JSON-RPC + REST + gRPC, express adapters). TS also forced by `@bloxchain/sdk` for meta-tx signing, so all agents + orchestrator are one bun package (`agents/`). a2a-go skipped: would duplicate ENS/Claude/meta-tx code in a 2nd language.
- Shape: one `DataPart` in, one `DataPart` out per message; replies are `Message`s (no A2A Task lifecycle). Long work acks immediately and runs async, continuing via further A2A messages (handoff/submit).
- Discovery: ENS `a2a` text = agent card URL. Agents publish their own (runtime key may write `a2a`), orchestrator writes `task-<id>.tasks.<parent>` `a2a`, platform writes resolver `a2a`.
- Verified: `bun agents/roundtrip.ts` (A -> B -> A over A2A, card fetch). Full fork run: plan -> 3 handoffs -> 3 `submitStage` -> `proposeSplit` -> dispute -> 2 rulings, resolver-3 offline slashed 50 PLAT, ENS task status `resolved`.
