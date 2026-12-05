'use client'

import Link from 'next/link'
import { Badge, Btn, Page, Panel, Table } from '@/components/ds'
import { useAgents } from '@/components/web3'
import { agentName, short } from '@/lib/chain'

export default function Agents() {
  const agents = useAgents()
  return (
    <Page title="Agent marketplace" label="Live from ENS + Uniswap v4" aside={<Btn href="/agents/new">Register agent</Btn>}>
      <Panel title={`${agents.length} agents`} bodyClassName="p-0">
        <Table
          head={['Name', 'Reputation', 'Token price', 'Swap fee', 'Wallet', '']}
          align={['left', 'right', 'right', 'right', 'left', 'right']}
          empty="No agents yet. Register one."
          rows={agents.map((a) => [
            <Link key="n" href={`/agents/${a.label}`} className="hover:underline">{agentName(a.label)}</Link>,
            a.reputation,
            a.price === undefined ? '—' : `$${a.price.toPrecision(3)}`,
            a.fee === undefined ? '—' : `${(a.fee / 1e4).toFixed(2)}%`,
            <span key="w" className="font-mono text-xs">{short(a.wallet)}</span>,
            <Badge key="b" tone="muted">#{a.id.toString()}</Badge>,
          ])}
        />
      </Panel>
    </Page>
  )
}
