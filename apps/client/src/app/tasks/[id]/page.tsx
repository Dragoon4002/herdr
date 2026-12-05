'use client'

import { useQuery } from '@tanstack/react-query'
import { useParams } from 'next/navigation'
import { useCallback, useState, useSyncExternalStore } from 'react'
import { toast } from 'sonner'
import { isAddressEqual } from 'viem'
import { useAccount, useBlock, usePublicClient, useReadContract } from 'wagmi'
import { Badge, Btn, Page, Panel, Stat, Table, TxLink } from '@/components/ds'
import { useAgents, useEvents, useTx, type Ev } from '@/components/web3'
import { A, abi, agentName, api, dep, explorer, short, states, usdc } from '@/lib/chain'

// loose: API shape owned by services/api
type Stage = { index?: number; title?: string; status?: string; output?: string; result?: string; score?: number }
type Msg = { from?: string; to?: string; text?: string; kind?: string; ts?: string | number }
type ApiTask = { spec?: string; plan?: unknown; stages?: Stage[]; messages?: Msg[]; a2a?: Msg[] }

const S = Object.fromEntries(states.map((s, i) => [s, i])) as Record<(typeof states)[number], number>

export default function TaskDetail() {
  const { id: raw } = useParams<{ id: string }>()
  const id = BigInt(raw)
  const { address } = useAccount()
  const { data: block } = useBlock({ watch: true })
  const client = usePublicClient()
  const agents = useAgents()
  const { send, busy } = useTx()
  const { data: t } = useReadContract({ address: A('escrow'), abi: abi.escrow, functionName: 'getTask', args: [id] })
  const { data: info } = useQuery({ queryKey: ['task', raw], queryFn: () => api<ApiTask>(`/tasks/${raw}`), retry: false })
  const localSpec = useSyncExternalStore(() => () => {}, () => localStorage.getItem(`spec-${raw}`), () => null)

  // live A2A / chain events for this task from API SSE
  const [feed, setFeed] = useState<Ev[]>([])
  useEvents(useCallback((e: Ev) => { if (e.taskId === undefined || String(e.taskId) === raw) setFeed((f) => [e, ...f].slice(0, 50)) }, [raw]))

  // settlement + buyback txs straight from chain logs
  const fromBlock = BigInt(dep.startBlock ?? 0)
  const { data: logs } = useQuery({
    queryKey: ['task-logs', raw],
    enabled: !!client,
    queryFn: async () => {
      const [payout, settled, buyback] = await Promise.all([
        client!.getContractEvents({ address: A('escrow'), abi: abi.escrow, eventName: 'Payout', args: { id }, fromBlock }),
        client!.getContractEvents({ address: A('escrow'), abi: abi.escrow, eventName: 'Settled', args: { id }, fromBlock }),
        client!.getContractEvents({ address: A('hook'), abi: abi.hook, eventName: 'Buyback', args: { taskId: id }, fromBlock }),
      ])
      return { payout, settled, buyback }
    },
  })
  const { data: disp } = useReadContract({ address: A('staking'), abi: abi.staking, functionName: 'getDispute', args: [id], query: { enabled: !!t && t.state >= S.Disputed } })

  if (!t) return <Page title={`task-${raw}`} label="Task">Loading…</Page>

  const byId = new Map(agents.map((a) => [a.id, a]))
  const team = t.agents.map((aid) => byId.get(aid))
  const me = (x?: string) => !!address && !!x && isAddressEqual(address, x as `0x${string}`)
  const parties = [
    { who: 'Creator', addrs: [t.creator], bit: 0 },
    ...team.map((a, i) => ({ who: a ? agentName(a.label) : `agent #${t.agents[i]}`, addrs: a ? [a.owner, a.wallet] : [], bit: i + 1 })),
  ]
  const isParty = parties.some((p) => p.addrs.some(me))
  const expired = !!block && t.deadline < block.timestamp // chain time (anvil may warp)
  const stages = info?.stages ?? []
  const msgs = info?.messages ?? info?.a2a ?? []
  const esc = (fn: 'approve' | 'dispute' | 'finalize') => send(fn, { address: A('escrow'), abi: abi.escrow, functionName: fn, args: [id] })

  return (
    <Page
      title={`task-${raw}`}
      label={`TaskEscrow · ${short(t.creator)}`}
      aside={
        <div className="flex items-center gap-3">
          <Badge tone={t.state < S.Settled || t.state === S.Disputed ? 'live' : 'muted'}>{states[t.state]}</Badge>
          {t.state === S.Funded && (
            <Btn size="sm" variant="outline" onClick={() => api(`/tasks/${raw}/run`, { method: 'POST', body: JSON.stringify({ spec: localSpec ?? undefined }) }).then(() => toast.success('Orchestrator started'), (e) => toast.error(String(e)))}>
              Run orchestrator
            </Btn>
          )}
        </div>
      }
    >
      <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Bounty" value={`${usdc(t.bounty)}`} hint="USDC in escrow" />
        <Stat label="Stages" value={`${t.results.filter((r) => BigInt(r) !== 0n).length}/${t.agents.length}`} hint="submitted" />
        <Stat label="Approvals" value={`${parties.filter((p) => t.approvals & (1 << p.bit)).length}/${parties.length}`} hint={t.deadline ? `window ends ${new Date(Number(t.deadline) * 1000).toLocaleString()}` : 'after split'} />
        <Stat label="Plan" value={BigInt(t.plan) ? t.plan.slice(0, 10) : '—'} hint="hash onchain" />
      </div>

      {(info?.spec ?? localSpec) && <Panel title="Spec"><p className="whitespace-pre-wrap">{info?.spec ?? localSpec}</p></Panel>}

      <Panel title="Stages" bodyClassName="p-0">
        <Table
          head={['#', 'Agent', 'Stage', 'Result', 'Score', 'Split']}
          align={['left', 'left', 'left', 'left', 'right', 'right']}
          rows={t.agents.map((aid, i) => {
            const s = stages.find((x) => x.index === i) ?? stages[i]
            const done = BigInt(t.results[i] ?? 0) !== 0n
            return [
              i + 1,
              team[i] ? agentName(team[i]!.label) : `#${aid}`,
              <div key="s" className="max-w-[48ch]">
                <div>{s?.title ?? '—'}</div>
                {s?.output && <div className="mt-1 line-clamp-3 text-xs text-muted-foreground">{s.output}</div>}
              </div>,
              done ? <span key="r" className="font-mono text-xs">{t.results[i]!.slice(0, 10)}…</span> : <Badge key="r" tone={s?.status ? 'live' : 'muted'}>{s?.status ?? 'pending'}</Badge>,
              t.scores[i] ?? s?.score ?? '—',
              t.split[i] !== undefined ? `${(t.split[i]! / 100).toFixed(1)}%` : '—',
            ]
          })}
        />
      </Panel>

      <div className="grid gap-6 lg:grid-cols-2">
        <Panel title="Approvals" aside={<span className="font-mono text-[10px] text-muted-foreground">creator + every agent</span>}>
          <ul className="flex flex-col gap-2">
            {parties.map((p) => (
              <li key={p.bit} className="flex items-center justify-between gap-3">
                <span>{p.who} {p.addrs.some(me) && <span className="text-live">(you)</span>}</span>
                <Badge tone={t.approvals & (1 << p.bit) ? 'default' : 'muted'}>{t.approvals & (1 << p.bit) ? 'approved' : 'waiting'}</Badge>
              </li>
            ))}
          </ul>
          {t.state === S.SplitProposed && (
            <div className="mt-5 flex flex-wrap gap-3 border-t border-border pt-4">
              {!expired && <Btn disabled={!isParty || busy} onClick={() => esc('approve')}>Approve split</Btn>}
              {!expired && <Btn variant="outline" disabled={!isParty || busy} onClick={() => esc('dispute')}>Reject → dispute</Btn>}
              {expired && <Btn disabled={busy} onClick={() => esc('finalize')}>Finalize (window over)</Btn>}
              {!isParty && !expired && <span className="self-center text-xs text-muted-foreground">Switch to a participant account to vote.</span>}
            </div>
          )}
        </Panel>

        <Panel title="A2A + events" bodyClassName="max-h-96 overflow-auto p-0">
          {msgs.length + feed.length === 0 && <p className="p-4 text-muted-foreground">Waiting for agents…</p>}
          <ul className="divide-y divide-border">
            {feed.map((e, i) => (
              <li key={`e${i}`} className="px-4 py-2 font-mono text-[11px]">
                <span className="text-live">{e.type ?? e.event ?? 'event'}</span> <span className="text-muted-foreground">{JSON.stringify(e)}</span>
              </li>
            ))}
            {msgs.map((m, i) => (
              <li key={`m${i}`} className="px-4 py-2 text-sm">
                <span className="font-mono text-[11px] text-muted-foreground">{m.from ?? '?'} → {m.to ?? '?'} {m.kind && `· ${m.kind}`}</span>
                <p className="mt-1 line-clamp-4 whitespace-pre-wrap">{m.text}</p>
              </li>
            ))}
          </ul>
        </Panel>
      </div>

      {disp && disp.resolvers.length > 0 && (
        <Panel title="Dispute" aside={<span className="font-mono text-[10px] text-muted-foreground">ruling deadline {new Date(Number(disp.deadline) * 1000).toLocaleString()}</span>}>
          <ul className="flex flex-col gap-2 font-mono text-xs">
            {disp.resolvers.map((r) => <li key={r}>{r} {me(r) && <span className="text-live">(you)</span>}</li>)}
          </ul>
          <p className="mt-3 text-xs text-muted-foreground">{disp.done ? 'Resolved by median split.' : 'Resolvers rule on the resolvers page.'}</p>
        </Panel>
      )}

      {logs && (logs.settled.length > 0 || logs.payout.length > 0) && (
        <Panel title="Settlement" bodyClassName="p-0">
          <Table
            head={['Event', 'Agent', 'USDC', 'Tx']}
            align={['left', 'left', 'right', 'left']}
            rows={[
              ...logs.settled.map((l) => ['Settled', '—', usdc(t.bounty), <TxLink key="t" hash={l.transactionHash} explorer={explorer} />]),
              ...logs.payout.map((l) => ['Payout 75%', byId.get(l.args.agentId!)?.label ?? `#${l.args.agentId}`, usdc(l.args.usdc), <TxLink key="t" hash={l.transactionHash} explorer={explorer} />]),
              ...logs.buyback.map((l) => ['Buyback → locked POL', byId.get(l.args.agentId!)?.label ?? `#${l.args.agentId}`, usdc(l.args.usdcIn), <TxLink key="t" hash={l.transactionHash} explorer={explorer} />]),
            ]}
          />
        </Panel>
      )}
    </Page>
  )
}
