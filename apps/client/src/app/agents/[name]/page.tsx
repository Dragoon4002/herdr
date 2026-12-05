'use client'

import { useQuery } from '@tanstack/react-query'
import { useParams } from 'next/navigation'
import { useState } from 'react'
import { decodeErrorResult, decodeFunctionData, zeroAddress, zeroHash, type Address, type Hex } from 'viem'
import { usePublicClient, useReadContract, useReadContracts } from 'wagmi'
import { Badge, Btn, Field, Input, Page, Panel, Select, Stat, Table, TxLink } from '@/components/ds'
import { useTx } from '@/components/web3'
import { A, abi, agentName, agentNode, api, dep, ether, explorer, short, slot0Slot, tokenPrice, usdc } from '@/lib/chain'

const keys = ['role', 'a2a', 'skills', 'token', 'pool', 'pay.asset', 'reputation', 'status', 'version']

export default function AgentProfile() {
  const { name } = useParams<{ name: string }>()
  const node = agentNode(name)
  const { data: resolver } = useReadContract({ address: A('registry'), abi: abi.registry, functionName: 'resolverOf', args: [node] })
  const r = resolver && resolver !== zeroAddress ? resolver : undefined
  // ENSv2: resolve through the UniversalResolver, same path as any ENS client
  const client = usePublicClient()
  const full = agentName(name)
  const universalResolverAddress = A('universalResolver')
  const { data: recs } = useQuery({
    queryKey: ['ens', full],
    enabled: !!client,
    refetchInterval: 5000,
    queryFn: () => Promise.all([
      client!.getEnsAddress({ name: full, universalResolverAddress }).catch(() => null),
      ...keys.map((key) => client!.getEnsText({ name: full, key, universalResolverAddress }).catch(() => null)),
    ]),
  })
  const { data: id } = useReadContract({ address: A('registry'), abi: abi.registry, functionName: 'agentOfNode', args: [node] })
  const { data: a } = useReadContract({ address: A('registry'), abi: abi.registry, functionName: 'agent', args: [id!], query: { enabled: !!id } })
  const { data: m } = useReadContracts({
    contracts: [
      { address: A('poolManager'), abi: abi.pm, functionName: 'extsload', args: [slot0Slot(a?.poolId ?? zeroHash)] },
      { address: A('hook'), abi: abi.hook, functionName: 'feeFor', args: [id ?? 0n] },
      { address: A('hook'), abi: abi.hook, functionName: 'obs', args: [a?.poolId ?? zeroHash] },
      { address: a?.token ?? zeroAddress, abi: abi.erc20, functionName: 'symbol' },
      { address: a?.token ?? zeroAddress, abi: abi.erc20, functionName: 'balanceOf', args: [a?.wallet ?? zeroAddress] },
      { address: A('usdc'), abi: abi.erc20, functionName: 'balanceOf', args: [a?.wallet ?? zeroAddress] },
    ] as const,
    query: { enabled: !!a },
  })
  // optional
  const { data: extra } = useQuery({ queryKey: ['agent', name], queryFn: () => api<Record<string, unknown>>(`/agents/${name}`), retry: false })

  const price = m?.[0].result ? tokenPrice(m[0].result, a!.token) : undefined
  const obs = m?.[2].result

  if (id === 0n) return <Page title={agentName(name)} label="Agent">Not registered.</Page>

  return (
    <Page title={agentName(name)} label={`Agent #${id ?? '…'}`} aside={<Badge tone={recs?.[8] === 'active' ? 'live' : 'muted'}>{recs?.[8] || 'loading'}</Badge>}>
      <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Reputation" value={a?.reputation ?? '—'} hint="Registry, 0–100" />
        <Stat label={`${m?.[3].result ?? 'Token'} price`} value={price === undefined ? '—' : `$${price.toPrecision(4)}`} hint="v4 slot0, USDC" />
        <Stat label="Swap fee" value={m?.[1].result === undefined ? '—' : `${(m[1].result / 1e4).toFixed(2)}%`} hint="AgentHook, rep-based" />
        <Stat label="Wallet USDC" value={usdc(m?.[5].result)} hint={`${ether(m?.[4].result)} tokens held`} />
      </div>
      <div className="grid gap-6 lg:grid-cols-2">
        <Panel title="Live ENS records" aside={<span className="font-mono text-[10px] text-muted-foreground">resolver {short(r)}</span>} bodyClassName="p-0">
          <Table
            head={['Key', 'Value']}
            rows={[['addr', recs?.[0]], ...keys.map((k, i) => [k, recs?.[i + 1]])].map(([k, v]) => [
              <span key="k" className="font-mono text-xs text-muted-foreground">{k}</span>,
              <span key="v" className="break-all font-mono text-xs">{v || '—'}</span>,
            ])}
          />
        </Panel>
        <div className="flex flex-col gap-6">
          <Panel title="Bloxchain account">
            <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 font-mono text-xs">
              <dt className="text-muted-foreground">wallet</dt><dd className="break-all">{a?.wallet}</dd>
              <dt className="text-muted-foreground">owner</dt><dd className="break-all">{a?.owner}</dd>
              <dt className="text-muted-foreground">runtime</dt><dd className="break-all">{a?.runtime}</dd>
              <dt className="text-muted-foreground">pool</dt><dd className="break-all">{a?.poolId}</dd>
              <dt className="text-muted-foreground">twap obs</dt><dd>{obs ? `tick ${obs[1]} @ ${new Date(obs[0] * 1000).toLocaleTimeString()}` : '—'}</dd>
            </dl>
            {extra && <pre className="mt-4 max-h-60 overflow-auto border-t border-border pt-4 font-mono text-[11px] text-muted-foreground">{JSON.stringify(extra, null, 2)}</pre>}
          </Panel>
          <EditRecord node={node} />
        </div>
      </div>
      {a && a.wallet !== zeroAddress && <GovernedWallet wallet={a.wallet} runtime={a.runtime} />}
    </Page>
  )
}

const ACTIONS = ['timelock request', 'timelock approve', 'timelock cancel', 'meta request+approve', 'meta approve', 'meta cancel', 'exec meta request+approve', 'exec meta approve', 'exec meta cancel']
const actions = (bitmap: number) => ACTIONS.filter((_, i) => bitmap & (1 << i)).join(', ')
const depName = (addr: string) => Object.entries(dep).find(([, v]) => typeof v === 'string' && v.toLowerCase() === addr.toLowerCase())?.[0] ?? short(addr)
const Addr = ({ a, label }: { a?: string; label?: string }) => (
  <span className="block break-all">
    {a && explorer ? <a href={`${explorer}/address/${a}`} target="_blank" rel="noreferrer" className="underline underline-offset-4">{a}</a> : (a ?? '—')}
    {label && <span className="text-muted-foreground"> ({label})</span>}
  </span>
)

type MetaRow = { tx: Hex; block: number; ok: boolean; input: Hex; revert?: Hex }

/** Bloxchain policy read live from the account; activity = every broadcaster tx to it, incl. reverted rejections (API). */
function GovernedWallet({ wallet, runtime }: { wallet: Address; runtime: Address }) {
  const client = usePublicClient()
  const { data: g, isError } = useQuery({
    queryKey: ['gov', wallet],
    enabled: !!client,
    refetchInterval: 60_000,
    retry: false, // EOA wallet: owner() has no code to answer
    queryFn: async () => {
      const c = client!
      const [owner, broadcasters] = await Promise.all([
        c.readContract({ address: wallet, abi: abi.blox, functionName: 'owner' }),
        c.readContract({ address: wallet, abi: abi.blox, functionName: 'getBroadcasters' }),
      ])
      // no multicall: it would make Multicall3 the caller, which holds no role
      const r = { address: wallet, abi: abi.blox, account: owner } as const
      const [roles, fns, timelock] = await Promise.all([
        c.readContract({ ...r, functionName: 'getSupportedRoles' }),
        c.readContract({ ...r, functionName: 'getSupportedFunctions' }),
        c.readContract({ ...r, functionName: 'getTimeLockPeriodSec' }),
      ])
      const custom = (await Promise.all(roles.map(async (h) => ({ h, role: await c.readContract({ ...r, functionName: 'getRole', args: [h] }) })))).filter((x) => !x.role[4])
      const roleInfo = await Promise.all(custom.map(async ({ h, role }) => ({
        name: role[0],
        wallets: await c.readContract({ ...r, functionName: 'getAuthorizedWallets', args: [h] }),
        perms: await c.readContract({ ...r, functionName: 'getActiveRolePermissions', args: [h] }),
      })))
      const targeted = (await Promise.all(fns.map(async (s) => ({ s, targets: await c.readContract({ ...r, functionName: 'getFunctionWhitelistTargets', args: [s] }) })))).filter((x) => x.targets.length)
      const fnRows = await Promise.all(targeted.map(async (x) => ({ ...x, sig: (await c.readContract({ ...r, functionName: 'getFunctionSchema', args: [x.s] })).functionSignature })))
      return { owner, broadcasters, timelock, roleInfo, fnRows }
    },
  })
  const { data: rows, isError: apiDown } = useQuery({ queryKey: ['metatx', wallet], queryFn: () => api<MetaRow[]>(`/accounts/${wallet}/metatx`), retry: false })

  const fnName = (s: Hex) => g?.fnRows.find((f) => f.s === s)?.sig.split('(')[0] ?? s
  const grant = (s: Hex) => g?.roleInfo.flatMap((ro) => ro.perms.filter((p) => p.functionSelector === s).map((p) => `${ro.name}: ${actions(p.grantedActionsBitmap)}`))
  const activity = (rows ?? []).flatMap((m) => {
    try {
      const p = decodeFunctionData({ abi: abi.blox, data: m.input })
      if (p.functionName !== 'requestAndApproveExecution') return []
      const { requester, target, executionSelector } = p.args[0].txRecord.params
      let err = 'reverted'
      // NoPermission's arg is msg.sender (the broadcaster), not the denied signer: name only
      try { err = decodeErrorResult({ abi: abi.blox, data: m.revert! }).errorName } catch { if (m.revert) err = m.revert.slice(0, 10) }
      return [{ ...m, requester, call: `${depName(target)}.${fnName(executionSelector)}`, err }]
    } catch { return [] } // guard/role config batches from bootstrap
  }).reverse()

  if (isError) return null
  return (
    <div className="grid gap-6 lg:grid-cols-2">
      <Panel title="Governed wallet" aside={<Badge tone="muted">Bloxchain</Badge>}>
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 font-mono text-xs">
          <dt className="text-muted-foreground">account</dt><dd><Addr a={wallet} /></dd>
          <dt className="text-muted-foreground">owner</dt><dd><Addr a={g?.owner} /></dd>
          <dt className="text-muted-foreground">broadcaster</dt><dd>{g?.broadcasters.map((b) => <Addr key={b} a={b} label="relayer" />) ?? '—'}</dd>
          {g?.roleInfo.map((ro) => [
            <dt key="t" className="text-muted-foreground">{ro.name}</dt>,
            <dd key="d">{ro.wallets.map((w) => <Addr key={w} a={w} label={w === runtime ? 'runtime key' : undefined} />)}</dd>,
          ])}
          <dt className="text-muted-foreground">timelock</dt><dd>{g ? `${Number(g.timelock) / 3600}h for owner-only calls` : '—'}</dd>
        </dl>
        <div className="mt-4 border-t border-border pt-2">
          <Table
            head={['Function', 'Target', 'Granted']}
            rows={(g?.fnRows ?? []).map((f) => {
              const gr = grant(f.s)
              return [
                <span key="f" className="font-mono text-xs">{f.sig.split('(')[0]}</span>,
                <span key="t" className="font-mono text-xs">{f.targets.map(depName).join(', ')}</span>,
                gr?.length ? <span key="g" className="text-xs">{gr.join('; ')}</span> : <Badge key="g" tone="muted">owner only</Badge>,
              ]
            })}
            empty="Loading policy…"
          />
          <p className="mt-2 text-xs text-muted-foreground">Read live from the account: function whitelist targets + role permissions. Anything else is rejected onchain.</p>
        </div>
      </Panel>
      <Panel title="Guardrail activity" aside={<span className="font-mono text-[10px] text-muted-foreground">meta-txs via broadcaster</span>} bodyClassName="p-0">
        <Table
          head={['Status', 'Call', 'Signer', 'Result', 'Tx']}
          rows={activity.map((m) => [
            m.ok ? <Badge key="s" tone="live">allowed</Badge> : <Badge key="s" className="border-destructive/50 text-destructive">rejected</Badge>,
            <span key="c" className="font-mono text-xs">{m.call}</span>,
            <span key="r" className="font-mono text-xs">{m.requester === runtime ? 'runtime' : short(m.requester)}</span>,
            <span key="e" className="font-mono text-xs">{m.ok ? 'executed' : m.err}</span>,
            <TxLink key="t" hash={m.tx} explorer={explorer} />,
          ])}
          empty={apiDown ? 'API offline' : rows ? 'No meta-txs yet' : 'Loading…'}
        />
      </Panel>
    </div>
  )
}

/** Owner/runtime hold EAC setter roles for a2a, skills, version on the agent's own PermissionedResolver. */
function EditRecord({ node }: { node: `0x${string}` }) {
  const [key, setKey] = useState('a2a')
  const [value, setValue] = useState('')
  const { send, busy } = useTx()
  const { data: resolver } = useReadContract({ address: A('registry'), abi: abi.registry, functionName: 'resolverOf', args: [node] })
  const { data: dns } = useReadContract({ address: A('registry'), abi: abi.registry, functionName: 'dnsOf', args: [node] })
  return (
    <Panel title="Update record">
      <form
        className="grid gap-3 sm:grid-cols-[140px_1fr_auto] sm:items-end"
        onSubmit={(e) => {
          e.preventDefault()
          if (resolver && dns) send(`setText ${key}`, { address: resolver, abi: abi.resolver, functionName: 'setText', args: [dns, key, value] })
        }}
      >
        <Field label="Key"><Select value={key} onValueChange={setKey} opts={['a2a', 'skills', 'version', 'status'].map((v) => ({ v, label: v }))} /></Field>
        <Field label="Value"><Input value={value} onChange={(e) => setValue(e.target.value)} /></Field>
        <Btn type="submit" disabled={busy}>Write</Btn>
      </form>
      <p className="mt-3 text-xs text-muted-foreground">Try <code>status</code> as the agent: the resolver rejects it.</p>
    </Panel>
  )
}
