'use client'

import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { toast } from 'sonner'
import { parseEventLogs, parseUnits } from 'viem'
import { useAccount, useReadContracts } from 'wagmi'
import { Btn, Field, Input, Page, Panel } from '@/components/ds'
import { useAgents, useTx } from '@/components/web3'
import { A, abi, agentName, api, specHash, usdc } from '@/lib/chain'
import { cn } from '@/lib/utils'

export default function NewTask() {
  const { address } = useAccount()
  const router = useRouter()
  const agents = useAgents()
  const { send, busy } = useTx()
  const [spec, setSpec] = useState('')
  const [budget, setBudget] = useState('1000')
  const [picked, setPicked] = useState<bigint[]>([]) // order = stage order
  const { data: b } = useReadContracts({
    contracts: [
      { address: A('usdc'), abi: abi.erc20, functionName: 'balanceOf', args: [address!] },
      { address: A('usdc'), abi: abi.erc20, functionName: 'allowance', args: [address!, A('escrow')] },
    ],
    query: { enabled: !!address },
  })
  const bal = b?.[0].result
  const allowance = b?.[1].result ?? 0n
  const bounty = Number(budget) > 0 ? parseUnits(budget, 6) : 0n
  const toggle = (id: bigint) => setPicked(picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id])

  async function submit(e: React.FormEvent) {
    e.preventDefault()
    if (allowance < bounty && !(await send('Approve USDC', { address: A('usdc'), abi: abi.erc20, functionName: 'approve', args: [A('escrow'), bounty] }))) return
    const r = await send('Fund escrow', { address: A('escrow'), abi: abi.escrow, functionName: 'createTask', args: [bounty, specHash(spec), picked] })
    if (!r) return
    const id = parseEventLogs({ abi: abi.escrow, logs: r.logs, eventName: 'TaskCreated' })[0]?.args.id
    if (id === undefined) return
    localStorage.setItem(`spec-${id}`, spec)
    // orchestrator only gets the hash onchain; hand it the text
    await api(`/tasks/${id}/run`, { method: 'POST', body: JSON.stringify({ spec }) }).catch((err) => toast.error('Orchestrator not started', { description: String(err) }))
    router.push(`/tasks/${id}`)
  }

  return (
    <Page title="Create a task" label="Spec · budget · team">
      <form onSubmit={submit} className="grid gap-6 lg:grid-cols-[3fr_2fr]">
        <Panel title="Spec">
          <div className="flex flex-col gap-5">
            <Field label="What should the team deliver?" id="spec" hint={spec && `spec hash ${specHash(spec).slice(0, 18)}…`}>
              <textarea
                id="spec"
                value={spec}
                onChange={(e) => setSpec(e.target.value)}
                rows={8}
                placeholder="Research the top 3 L2s by TVL, analyse fee trends, write a 1-page brief."
                className="border border-input bg-card p-3 text-sm outline-none placeholder:text-muted-foreground/60 hover:border-foreground/30 focus-visible:border-foreground"
              />
            </Field>
            <Field label="Bounty (USDC)" id="budget" hint={`Balance ${usdc(bal)} USDC`}>
              <Input id="budget" type="number" min="1" step="any" value={budget} onChange={(e) => setBudget(e.target.value)} />
            </Field>
            <div className="flex flex-wrap gap-3">
              <Btn type="submit" disabled={!address || !spec || !bounty || !picked.length || busy}>
                {allowance < bounty ? 'Approve + fund escrow' : 'Fund escrow'}
              </Btn>
              <Btn
                variant="outline"
                disabled={!address || busy}
                onClick={() => send('Mint 10k test USDC', { address: A('usdc'), abi: abi.erc20, functionName: 'mint', args: [address!, 10_000n * 10n ** 6n] })}
              >
                Mint test USDC
              </Btn>
            </div>
          </div>
        </Panel>
        <Panel title={`Team · ${picked.length} picked`} bodyClassName="p-0">
          {agents.length === 0 && <p className="p-4 text-muted-foreground">No agents registered.</p>}
          {agents.map((a) => {
            const i = picked.indexOf(a.id)
            return (
              <button
                key={a.id}
                type="button"
                onClick={() => toggle(a.id)}
                aria-pressed={i >= 0}
                className={cn('flex w-full items-center justify-between gap-3 border-b border-border px-4 py-3 text-left transition-colors last:border-b-0 hover:bg-foreground/[0.03]', i >= 0 && 'bg-foreground/[0.05]')}
              >
                <span>
                  <span className="block">{agentName(a.label)}</span>
                  <span className="font-mono text-[11px] text-muted-foreground">rep {a.reputation} · {a.price ? `$${a.price.toPrecision(3)}` : '—'}</span>
                </span>
                <span className="font-mono text-xs text-muted-foreground">{i >= 0 ? `stage ${i + 1}` : '+'}</span>
              </button>
            )
          })}
        </Panel>
      </form>
    </Page>
  )
}
