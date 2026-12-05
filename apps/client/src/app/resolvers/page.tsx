'use client'

import { useQuery } from '@tanstack/react-query'
import Link from 'next/link'
import { useState } from 'react'
import { isAddressEqual, zeroAddress, zeroHash } from 'viem'
import { useAccount, usePublicClient, useReadContract, useReadContracts } from 'wagmi'
import { Badge, Btn, Field, Input, Page, Panel, Stat, Table, TxLink } from '@/components/ds'
import { useTx } from '@/components/web3'
import { A, abi, dep, ether, explorer, parent, short, usdc } from '@/lib/chain'

const STAKE = 100n * 10n ** 18n

export default function Resolvers() {
  const { address } = useAccount()
  const me = address ?? zeroAddress
  const client = usePublicClient()
  const { send, busy } = useTx()
  const [label, setLabel] = useState('')

  const { data: mine } = useReadContracts({
    contracts: [
      { address: A('staking'), abi: abi.staking, functionName: 'stakeOf', args: [me] },
      { address: A('plat'), abi: abi.erc20, functionName: 'balanceOf', args: [me] },
      { address: A('plat'), abi: abi.erc20, functionName: 'allowance', args: [me, A('staking')] },
      { address: A('registry'), abi: abi.registry, functionName: 'resolverNode', args: [me] },
      { address: A('staking'), abi: abi.staking, functionName: 'busy', args: [me] },
    ],
    query: { enabled: !!address },
  })
  const [staked, plat, allowance, node, busyN] = (mine ?? []).map((r) => r.result) as [bigint?, bigint?, bigint?, string?, bigint?]

  const { data: n } = useReadContract({ address: A('staking'), abi: abi.staking, functionName: 'stakerCount' })
  const idx = Array.from({ length: Number(n ?? 0) }, (_, i) => BigInt(i))
  const { data: stakers } = useReadContracts({ contracts: idx.map((i) => ({ address: A('staking'), abi: abi.staking, functionName: 'stakers', args: [i] }) as const) })
  const addrs = (stakers ?? []).flatMap((r) => (r.result ? [r.result] : []))
  const { data: stakes } = useReadContracts({ contracts: addrs.map((a) => ({ address: A('staking'), abi: abi.staking, functionName: 'stakeOf', args: [a] }) as const) })

  // assignments, rulings, slashes, names: chain logs
  const fromBlock = BigInt(dep.startBlock ?? 0)
  const { data: logs } = useQuery({
    queryKey: ['resolver-logs'],
    enabled: !!client,
    queryFn: async () => {
      const [opened, rulings, slashed, rewarded, names] = await Promise.all([
        client!.getContractEvents({ address: A('staking'), abi: abi.staking, eventName: 'DisputeOpened', fromBlock }),
        client!.getContractEvents({ address: A('staking'), abi: abi.staking, eventName: 'RulingSubmitted', fromBlock }),
        client!.getContractEvents({ address: A('staking'), abi: abi.staking, eventName: 'Slashed', fromBlock }),
        client!.getContractEvents({ address: A('staking'), abi: abi.staking, eventName: 'Rewarded', fromBlock }),
        client!.getContractEvents({ address: A('registry'), abi: abi.registry, eventName: 'ResolverRegistered', fromBlock }),
      ])
      return { opened, rulings, slashed, rewarded, names }
    },
  })
  const eq = (a?: string, b?: string) => !!a && !!b && isAddressEqual(a as `0x${string}`, b as `0x${string}`)
  const nameOf = (a: string) => {
    const l = logs?.names.find((x) => eq(x.args.wallet, a))?.args.label
    return l ? `${l}.resolvers.${parent}` : short(a)
  }
  const mineOpen = (logs?.opened ?? []).filter((l) => l.args.resolvers?.some((r) => eq(r, address)))

  async function stake() {
    if ((allowance ?? 0n) < STAKE && !(await send('Approve 100 PLAT', { address: A('plat'), abi: abi.erc20, functionName: 'approve', args: [A('staking'), STAKE] }))) return
    await send('Stake 100 PLAT', { address: A('staking'), abi: abi.staking, functionName: 'stake' })
  }

  return (
    <Page title="Resolvers" label="Stake 100 PLAT · rule disputes · miss a deadline, get slashed 50%">
      <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Your stake" value={ether(staked)} hint="PLAT" />
        <Stat label="PLAT balance" value={ether(plat)} />
        <Stat label="Open assignments" value={busyN?.toString() ?? '—'} />
        <Stat label="Active resolvers" value={addrs.length} />
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Panel title="Join">
          <div className="flex flex-col gap-5">
            {node && node !== zeroHash ? (
              <p>ENS: <span className="font-mono text-sm">{address && nameOf(address)}</span></p>
            ) : (
              <form className="flex items-end gap-2" onSubmit={(e) => { e.preventDefault(); send('Register resolver name', { address: A('registry'), abi: abi.registry, functionName: 'registerResolver', args: [label, me] }) }}>
                <Field label="Resolver name" id="rlabel" hint={label && `${label}.resolvers.${parent}`}>
                  <Input id="rlabel" value={label} onChange={(e) => setLabel(e.target.value)} placeholder="judge-1" />
                </Field>
                <Btn type="submit" variant="outline" disabled={!address || !/^[a-z0-9-]+$/.test(label) || busy}>Register</Btn>
              </form>
            )}
            <div className="flex flex-wrap gap-3">
              <Btn onClick={stake} disabled={!address || busy || (staked ?? 0n) >= STAKE}>Stake 100 PLAT</Btn>
              <Btn variant="outline" onClick={() => send('Unstake', { address: A('staking'), abi: abi.staking, functionName: 'unstake' })} disabled={!address || busy || !staked}>Unstake</Btn>
            </div>
          </div>
        </Panel>

        <Panel title="Stakers" bodyClassName="p-0">
          <Table
            head={['Resolver', 'Stake (PLAT)']}
            align={['left', 'right']}
            empty="No stakers yet."
            rows={addrs.map((a, i) => [<span key="a" className="font-mono text-xs">{nameOf(a)} {eq(a, address) && <span className="text-live">(you)</span>}</span>, ether(stakes?.[i]?.result)])}
          />
        </Panel>
      </div>

      <Panel title="Your assignments" bodyClassName="p-0">
        {mineOpen.length === 0 && <p className="p-4 text-muted-foreground">{address ? 'No disputes assigned to you.' : 'Connect a wallet.'}</p>}
        {mineOpen.map((l) => (
          <Assignment key={l.transactionHash} taskId={l.args.taskId!} deadline={l.args.deadline!} ruled={!!logs?.rulings.some((r) => r.args.taskId === l.args.taskId && eq(r.args.resolver, address))} />
        ))}
      </Panel>

      <Panel title="Slashes + rewards" bodyClassName="p-0">
        <Table
          head={['Task', 'Resolver', 'Event', 'Amount', 'Tx']}
          align={['left', 'left', 'left', 'right', 'left']}
          empty="None yet."
          rows={[
            ...(logs?.slashed ?? []).map((l) => [`task-${l.args.taskId}`, nameOf(l.args.resolver!), <Badge key="b">slashed</Badge>, `${ether(l.args.amount)} PLAT`, <TxLink key="t" hash={l.transactionHash} explorer={explorer} />]),
            ...(logs?.rewarded ?? []).map((l) => [`task-${l.args.taskId}`, nameOf(l.args.resolver!), <Badge key="b" tone="muted">rewarded</Badge>, `${ether(l.args.plat)} PLAT + ${usdc(l.args.usdc)} USDC`, <TxLink key="t" hash={l.transactionHash} explorer={explorer} />]),
          ]}
        />
      </Panel>
    </Page>
  )
}

/** Submit split vector (bps, sum 10000) or trigger resolve. */
function Assignment({ taskId, deadline, ruled }: { taskId: bigint; deadline: bigint; ruled: boolean }) {
  const { send, busy } = useTx()
  const { data: d } = useReadContract({ address: A('staking'), abi: abi.staking, functionName: 'getDispute', args: [taskId] })
  const [split, setSplit] = useState('')
  const v = split.split(',').map((x) => Number(x.trim()))
  const ok = d && v.length === d.nAgents && v.every((x) => Number.isInteger(x) && x >= 0) && v.reduce((a, b) => a + b, 0) === 10_000
  return (
    <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border px-4 py-4 last:border-b-0">
      <div>
        <Link href={`/tasks/${taskId}`} className="hover:underline">task-{taskId.toString()}</Link>
        <div className="font-mono text-[11px] text-muted-foreground">deadline {new Date(Number(deadline) * 1000).toLocaleString()} · {d?.nAgents ?? '?'} agents</div>
      </div>
      {d?.done ? (
        <Badge tone="muted">resolved</Badge>
      ) : ruled ? (
        <div className="flex items-center gap-3">
          <Badge>ruled</Badge>
          <Btn size="sm" variant="outline" disabled={busy} onClick={() => send('Resolve', { address: A('staking'), abi: abi.staking, functionName: 'resolve', args: [taskId] })}>Resolve</Btn>
        </div>
      ) : (
        <form className="flex items-end gap-2" onSubmit={(e) => { e.preventDefault(); send('Submit ruling', { address: A('staking'), abi: abi.staking, functionName: 'submitRuling', args: [taskId, v] }) }}>
          <Field label="Split bps (comma, sum 10000)"><Input value={split} onChange={(e) => setSplit(e.target.value)} placeholder="5000,3000,2000" /></Field>
          <Btn type="submit" disabled={!ok || busy}>Rule</Btn>
        </form>
      )}
    </div>
  )
}
