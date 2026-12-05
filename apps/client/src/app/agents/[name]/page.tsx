'use client'

import { useQuery } from '@tanstack/react-query'
import { useParams } from 'next/navigation'
import { useState } from 'react'
import { zeroAddress, zeroHash } from 'viem'
import { useReadContract, useReadContracts } from 'wagmi'
import { Badge, Btn, Field, Input, Page, Panel, Select, Stat, Table } from '@/components/ds'
import { useTx } from '@/components/web3'
import { A, abi, agentName, agentNode, api, ether, short, slot0Slot, tokenPrice, usdc } from '@/lib/chain'

const keys = ['role', 'a2a', 'skills', 'token', 'pool', 'pay.asset', 'reputation', 'status', 'version']

export default function AgentProfile() {
  const { name } = useParams<{ name: string }>()
  const node = agentNode(name)
  // live ENS: registry → resolver → records
  const { data: resolver } = useReadContract({ address: A('ensRegistry'), abi: abi.ens, functionName: 'resolver', args: [node] })
  const r = resolver && resolver !== zeroAddress ? resolver : undefined
  const { data: addr } = useReadContract({ address: r, abi: abi.resolver, functionName: 'addr', args: [node], query: { enabled: !!r } })
  const { data: texts } = useReadContracts({
    contracts: keys.map((k) => ({ address: r!, abi: abi.resolver, functionName: 'text', args: [node, k] }) as const),
    query: { enabled: !!r },
  })
  const recs = [{ result: addr }, ...(texts ?? [])]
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
  // off-chain extras (Bloxchain roles etc.) from API; optional
  const { data: extra } = useQuery({ queryKey: ['agent', name], queryFn: () => api<Record<string, unknown>>(`/agents/${name}`), retry: false })

  const price = m?.[0].result ? tokenPrice(m[0].result, a!.token) : undefined
  const obs = m?.[2].result

  if (id === 0n) return <Page title={agentName(name)} label="Agent">Not registered.</Page>

  return (
    <Page title={agentName(name)} label={`Agent #${id ?? '…'}`} aside={<Badge tone={recs?.[8]?.result === 'active' ? 'live' : 'muted'}>{(recs?.[8]?.result as string) || 'loading'}</Badge>}>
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
            rows={[['addr', recs?.[0]?.result as string], ...keys.map((k, i) => [k, recs?.[i + 1]?.result as string])].map(([k, v]) => [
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
    </Page>
  )
}

/** Owner/runtime may write a2a, skills, version only (resolver enforces). */
function EditRecord({ node }: { node: `0x${string}` }) {
  const [key, setKey] = useState('a2a')
  const [value, setValue] = useState('')
  const { send, busy } = useTx()
  return (
    <Panel title="Update record">
      <form
        className="grid gap-3 sm:grid-cols-[140px_1fr_auto] sm:items-end"
        onSubmit={(e) => {
          e.preventDefault()
          send(`setText ${key}`, { address: A('registry'), abi: abi.registry, functionName: 'setText', args: [node, key, value] })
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
