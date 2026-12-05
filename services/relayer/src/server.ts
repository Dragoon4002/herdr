// Bloxchain Broadcaster. POST /meta-tx {account, metaTx, kind?} -> broadcasts signed EIP-712 meta-tx.
import { Hono } from 'hono';
import { isAddress } from 'viem';
import { ACCOUNTS_FILE, broadcast, loadJson, relayer, reviveMetaTx, toJson, type Kind } from './lib';

const PORT = Number(process.env.RELAYER_PORT ?? 8082);
const KINDS: Kind[] = ['execute', 'guardConfig', 'roleConfig'];
let queue: Promise<unknown> = Promise.resolve();
// c.json can't serialize bigint
const json = (body: unknown, status = 200) => new Response(toJson(body), { status, headers: { 'content-type': 'application/json' } });
const known = async () =>
  (await Bun.file(ACCOUNTS_FILE).exists())
    ? Object.values((await loadJson(ACCOUNTS_FILE)).accounts as Record<string, { address: string }>).map((a) => a.address.toLowerCase())
    : [];

const app = new Hono();
app.get('/health', () => json({ ok: true, broadcaster: relayer.address }));
app.get('/accounts', () => new Response(Bun.file(ACCOUNTS_FILE)));
app.post('/meta-tx', async (c) => {
  try {
    const { account, metaTx, kind = 'execute' } = reviveMetaTx(await c.req.text());
    if (!account || !isAddress(account) || !metaTx?.signature || !KINDS.includes(kind)) return json({ error: 'need {account, metaTx(signed), kind?}' }, 400);
    // only pay gas for Paycall-governed accounts
    if (!(await known()).includes(account.toLowerCase())) return json({ error: 'unknown account' }, 403);
    // ponytail: global lock keeps relayer EOA nonces ordered; per-account queue if throughput matters
    const p = queue.catch(() => {}).then(() => broadcast(account, metaTx, kind));
    queue = p;
    const r = await p;
    console.log(`${kind} ${account} -> ${r.hash} ${r.status} ${r.inner.map((o) => o.status).join(',')}`);
    return json(r);
  } catch (e) {
    return json({ error: (e as Error).message.split('\n')[0] }, 500);
  }
});
app.notFound(() => json({ error: 'not found' }, 404));

export default { port: PORT, fetch: app.fetch };
console.log(`relayer :${PORT} broadcaster ${relayer.address}`);
