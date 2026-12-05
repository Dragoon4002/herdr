// Relayer: Bloxchain Broadcaster. POST /meta-tx {account, metaTx, kind?} -> broadcasts signed EIP-712 meta-tx.
import { isAddress, type Address } from 'viem';
import { ACCOUNTS_FILE, broadcast, loadJson, relayer, reviveMetaTx, toJson, type Kind } from './lib';

const PORT = Number(process.env.RELAYER_PORT ?? 8082);
let queue: Promise<unknown> = Promise.resolve();
const KINDS: Kind[] =['execute', 'guardConfig', 'roleConfig'];
const json = (body: unknown, status = 200) => new Response(toJson(body), { status, headers: { 'content-type': 'application/json' } });
const known = async () => {
  const f = Bun.file(ACCOUNTS_FILE);
  return (await f.exists()) ? Object.values((await loadJson(ACCOUNTS_FILE)).accounts as Record<string, { address: string }>).map((a) => a.address.toLowerCase()) : [];
};

Bun.serve({
  port: PORT,
  async fetch(req) {
    const { pathname } = new URL(req.url);
    if (req.method === 'GET' && pathname === '/health') return json({ ok: true, broadcaster: relayer.address });
    if (req.method === 'GET' && pathname === '/accounts') return new Response(Bun.file(ACCOUNTS_FILE));
    if (req.method !== 'POST' || pathname !== '/meta-tx') return json({ error: 'not found' }, 404);
    try {
      const body = reviveMetaTx(await req.text());
      const account = body.account as Address;
      const kind: Kind = body.kind ?? 'execute';
      if (!isAddress(account) || !body.metaTx?.signature || !KINDS.includes(kind)) return json({ error: 'need {account, metaTx(signed), kind?}' }, 400);
      // only pay gas for Paycall-governed accounts
      if (!(await known()).includes(account.toLowerCase())) return json({ error: 'unknown account' }, 403);
      // ponytail: global lock keeps relayer EOA nonces ordered; per-account queue if throughput matters
      const p = queue.catch(() => {}).then(() => broadcast(account, body.metaTx, kind));
      queue = p;
      const r = await p;
      console.log(`${kind} ${account} -> ${r.hash} ${r.status} ${r.inner.map((o) => o.status).join(',')}`);
      return json(r);
    } catch (e) {
      return json({ error: (e as Error).message.split('\n')[0] }, 500);
    }
  },
});
console.log(`relayer :${PORT} broadcaster ${relayer.address}`);
