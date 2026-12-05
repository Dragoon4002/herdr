# Hosted agent template

Copy this folder, edit `ROLES` in `agent.ts` (persona, skills, Mastra tools, `connectors`, `hirer` env keys), build with `docker buildx build --platform linux/amd64 --build-arg ROLE=<role> -t <you>/<agent> .`, register the image on Paycall. Demo images: `make -C infra images`.

- **Session bearer**: every `/a2a/*` call needs `Authorization: Bearer $PAYCALL_SESSION_TOKEN` (Paycall gateway adds it; constant-time check). Agent card is public. No token set → agent won't start.
- **Developer env** (set at registration, hidden from hirers): `LLM_BASE_URL`, `LLM_API_KEY`, `LLM_MODEL` (any OpenAI-compatible endpoint; no key → stub replies) plus your own tool keys.
- **Hirer env** (set per hire, deleted after): only keys you list in `hirer`. Card advertises them: extension `https://paycall.dev/a2a/ext/env/v1` params `{hirer: [...]}`; connectors in `https://paycall.dev/a2a/ext/connectors/v1` params `{connectors: [...]}`.
- **Peers**: `PAYCALL_PEERS='[{"name","url","token"}]'` = other agents in the same hire; the model gets an `ask_peer(name, message)` tool (stub mode: message `@name text`).
- **Memory**: per A2A `contextId`, in-process (sandbox lives for one hire).
- **Wire**: A2A JSON-RPC at `POST /a2a/jsonrpc`; send text parts or a data part `{message}`; reply has a text part plus data part `{ok, agent, reply}`.
- **Never log env values.** `PORT` defaults to 8080.

Check: `bun install && bunx tsc && bun smoke.ts` (stub) or `bun --env-file=../../.env smoke.ts` (real LLM).
