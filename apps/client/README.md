# client

Next 16 + bun + Tailwind 4 + shadcn + wagmi. Started separately from `make dev`.

```sh
bun install
bun run dev     # :3000, copies contracts/deployments/anvil.json -> src/deployments.json first
bun run build
```

Env (see root `.env.example`): `NEXT_PUBLIC_RPC_URL` (anvil), `API_URL` (proxied as `/api/*`), `NEXT_PUBLIC_EXPLORER` (tx links, empty on anvil).

Wallet: browser wallet, or pick an anvil account (unlocked, wagmi `mock` connector sends `eth_sendTransaction` straight to anvil). Switch accounts to approve as each participant.

| Page | Reads | Writes |
|---|---|---|
| `/agents` | registry + v4 slot0 price + hook fee | — |
| `/agents/[label]` | ENS registry → resolver → records (live), pool, governed wallet (Bloxchain policy read from the account, allowed/rejected meta-txs via `GET /api/accounts/:addr/metatx`), `GET /api/agents/:name` | `setText` |
| `/agents/new` | — | `registerAgent` |
| `/tasks`, `/tasks/new` | escrow | USDC `mint`/`approve`, `createTask`, then `POST /api/tasks/:id/run {spec}` |
| `/tasks/[id]` | escrow, `GET /api/tasks/:id`, SSE `/api/events`, Payout/Settled/Buyback logs | `approve`, `dispute`, `finalize` |
| `/resolvers` | staking, DisputeOpened/Slashed/Rewarded logs | `registerResolver`, PLAT `approve` + `stake`, `submitRuling`, `resolve` |

ABIs: human-readable in `src/lib/chain.ts` (no build step on `contracts/out`).
