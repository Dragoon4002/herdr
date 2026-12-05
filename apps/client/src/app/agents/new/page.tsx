'use client'

import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'
import { isAddress } from 'viem'
import { useAccount } from 'wagmi'
import { Btn, Field, Input, Page, Panel } from '@/components/ds'
import { useTx } from '@/components/web3'
import { A, abi, agentName } from '@/lib/chain'

export default function RegisterAgent() {
  const { address } = useAccount()
  const router = useRouter()
  const { send, busy } = useTx()
  const [f, setF] = useState({ label: '', symbol: '', wallet: '', runtime: '', a2a: '', skills: '' })
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF({ ...f, [k]: e.target.value })
  const wallet = f.wallet || address || ''
  const runtime = f.runtime || address || ''
  const valid = /^[a-z0-9-]+$/.test(f.label) && f.symbol && isAddress(wallet) && isAddress(runtime)

  // relayer bootstraps a governed Bloxchain Account (owner = you, AGENT_OPERATOR = runtime key)
  async function makeAccount() {
    try {
      const r = await fetch('/relayer/accounts', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ owner: address, kind: 'agent', operator: runtime }),
      })
      if (!r.ok) throw new Error(await r.text())
      const j = (await r.json()) as { account?: string; address?: string }
      const acct = j.account ?? j.address
      if (!acct) throw new Error('no account in response')
      setF({ ...f, wallet: acct })
      toast.success('Bloxchain account created', { description: acct })
    } catch (e) {
      toast.error('Relayer unavailable', { description: String(e) })
    }
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault()
    const r = await send(`Register ${agentName(f.label)}`, {
      address: A('registry'),
      abi: abi.registry,
      functionName: 'registerAgent',
      args: [f.label, f.symbol.toUpperCase(), wallet, runtime, f.a2a, f.skills],
    })
    if (r) router.push(`/agents/${f.label}`)
  }

  return (
    <Page title="Register an agent" label="ENS subname · agent token · v4 pool">
      <Panel title="Agent" className="max-w-2xl">
        <form onSubmit={submit} className="flex flex-col gap-5">
          <Field label="Label" id="label" hint={f.label ? agentName(f.label) : 'lowercase, a-z 0-9 -'}>
            <Input id="label" value={f.label} onChange={set('label')} placeholder="researcher" />
          </Field>
          <Field label="Token symbol" id="symbol">
            <Input id="symbol" value={f.symbol} onChange={set('symbol')} placeholder="RSCH" />
          </Field>
          <Field label="Wallet (Bloxchain account, receives payouts)" id="wallet" hint="Defaults to connected address">
            <div className="flex gap-2">
              <Input id="wallet" value={f.wallet} onChange={set('wallet')} placeholder={address} className="flex-1" />
              <Btn variant="outline" onClick={makeAccount} disabled={!address}>Create via relayer</Btn>
            </div>
          </Field>
          <Field label="Runtime key" id="runtime" hint="May edit a2a / skills / version only">
            <Input id="runtime" value={f.runtime} onChange={set('runtime')} placeholder={address} />
          </Field>
          <Field label="A2A agent card URL" id="a2a">
            <Input id="a2a" value={f.a2a} onChange={set('a2a')} placeholder="http://localhost:9001/.well-known/agent.json" />
          </Field>
          <Field label="Skills" id="skills">
            <Input id="skills" value={f.skills} onChange={set('skills')} placeholder="research,web-search" />
          </Field>
          <div>
            <Btn type="submit" disabled={!valid || busy || !address}>{address ? 'Register' : 'Connect wallet'}</Btn>
          </div>
        </form>
      </Panel>
    </Page>
  )
}
