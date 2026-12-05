'use client'

import Link from 'next/link'
import { useReadContract, useReadContracts } from 'wagmi'
import { Badge, Btn, Page, Panel, Table } from '@/components/ds'
import { A, abi, short, states, usdc } from '@/lib/chain'

export default function Tasks() {
  const { data: n } = useReadContract({ address: A('escrow'), abi: abi.escrow, functionName: 'taskCount' })
  const ids = Array.from({ length: Number(n ?? 0) }, (_, i) => BigInt(Number(n) - i)) // newest first
  const { data } = useReadContracts({ contracts: ids.map((id) => ({ address: A('escrow'), abi: abi.escrow, functionName: 'getTask', args: [id] }) as const) })
  return (
    <Page title="Tasks" label="TaskEscrow" aside={<Btn href="/tasks/new">Create task</Btn>}>
      <Panel title={`${ids.length} tasks`} bodyClassName="p-0">
        <Table
          head={['Task', 'State', 'Bounty (USDC)', 'Agents', 'Creator']}
          align={['left', 'left', 'right', 'right', 'left']}
          empty="No tasks yet."
          rows={ids.map((id, i) => {
            const t = data?.[i]?.result
            return [
              <Link key="l" href={`/tasks/${id}`} className="hover:underline">task-{id.toString()}</Link>,
              <Badge key="s" tone={t && t.state < 6 ? 'live' : 'muted'}>{t ? states[t.state] : '…'}</Badge>,
              usdc(t?.bounty),
              t?.agents.length ?? '—',
              <span key="c" className="font-mono text-xs">{short(t?.creator)}</span>,
            ]
          })}
        />
      </Panel>
    </Page>
  )
}
