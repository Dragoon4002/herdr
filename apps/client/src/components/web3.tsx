'use client'

import { QueryClient, QueryClientProvider, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState, useSyncExternalStore, type ReactNode } from 'react'
import { toast } from 'sonner'
import { WagmiProvider, useAccount, useConfig, useConnect, useDisconnect, useReadContract, useReadContracts } from 'wagmi'
import { waitForTransactionReceipt, writeContract } from 'wagmi/actions'
import type { Abi } from 'viem'
import { Btn, Select } from '@/components/ds'
import { A, abi, anvilAccounts, chain, short, slot0Slot, tokenPrice, wagmiConfig } from '@/lib/chain'

export function Providers({ children }: { children: ReactNode }) {
  const [qc] = useState(() => new QueryClient({ defaultOptions: { queries: { refetchInterval: 4000 } } }))
  return (
    <WagmiProvider config={wagmiConfig}>
      <QueryClientProvider client={qc}>
        <Live />
        {children}
      </QueryClientProvider>
    </WagmiProvider>
  )
}

export type Ev = { type?: string; event?: string; [k: string]: unknown }
const listeners = new Set<(e: Ev) => void>()
/** Subscribe to API SSE events (indexed chain events). */
export function useEvents(fn: (e: Ev) => void) {
  useEffect(() => {
    listeners.add(fn)
    return () => void listeners.delete(fn)
  }, [fn])
}

/** One SSE connection: any indexed event → refetch all queries + notify listeners. */
function Live() {
  const qc = useQueryClient()
  useEffect(() => {
    const es = new EventSource('/api/events')
    es.onmessage = (m) => {
      let e: Ev
      try { e = JSON.parse(m.data) } catch { e = { type: m.data } }
      listeners.forEach((f) => f(e))
      qc.invalidateQueries()
    }
    return () => es.close()
  }, [qc])
  return null
}

const noop = () => () => {}
const errMsg = (e: unknown) => (e as { shortMessage?: string }).shortMessage ?? (e instanceof Error ? e.message : String(e))

/** writeContract + wait + toast. Returns receipt or undefined on failure. */
export function useTx() {
  const config = useConfig()
  const qc = useQueryClient()
  const [busy, setBusy] = useState(false)
  async function send(label: string, req: { address: `0x${string}`; abi: Abi; functionName: string; args?: readonly unknown[] }) {
    setBusy(true)
    const id = toast.loading(label)
    try {
      const hash = await writeContract(config, { ...req, chainId: chain.id } as Parameters<typeof writeContract>[1])
      const r = await waitForTransactionReceipt(config, { hash })
      if (r.status !== 'success') throw new Error(`reverted ${hash}`)
      toast.success(`${label} ✓`, { id, description: short(hash) })
      qc.invalidateQueries()
      return r
    } catch (e) {
      toast.error(`${label} failed`, { id, description: errMsg(e) })
    } finally {
      setBusy(false)
    }
  }
  return { send, busy }
}

/** Injected wallet or anvil demo account picker. */
export function Wallet() {
  const { address, isConnected } = useAccount()
  const { connectors, connect } = useConnect()
  const { disconnect } = useDisconnect()
  const mounted = useSyncExternalStore(noop, () => true, () => false) // client-only
  if (!mounted) return null
  const demo = connectors.slice(1)
  const pick = (v: string) => {
    if (v === 'injected') return connect({ connector: connectors[0]!, chainId: chain.id })
    connect({ connector: demo[Number(v)]!, chainId: chain.id })
  }
  if (isConnected)
    return (
      <Btn size="sm" variant="outline" onClick={() => disconnect()} title="Disconnect">
        {short(address)}
      </Btn>
    )
  return (
    <Select
      placeholder="Connect"
      onValueChange={pick}
      className="h-8 w-44 text-[13px] data-[size=default]:h-8"
      opts={[{ v: 'injected', label: 'Browser wallet' }, ...anvilAccounts.map((a, i) => ({ v: String(i), label: `Anvil #${i} ${short(a)}` }))]}
    />
  )
}

/** All registered agents (id = index + 1) with live pool price + hook fee. */
export function useAgents() {
  const { data: n } = useReadContract({ address: A('registry'), abi: abi.registry, functionName: 'agentCount' })
  const ids = Array.from({ length: Number(n ?? 0) }, (_, i) => BigInt(i + 1))
  const { data: rows } = useReadContracts({ contracts: ids.map((id) => ({ address: A('registry'), abi: abi.registry, functionName: 'agent', args: [id] }) as const) })
  const agents = (rows ?? []).flatMap((r, i) => (r.result ? [{ id: ids[i]!, ...r.result }] : []))
  const { data: extra } = useReadContracts({
    contracts: agents.flatMap((a) => [
      { address: A('poolManager'), abi: abi.pm, functionName: 'extsload', args: [slot0Slot(a.poolId)] } as const,
      { address: A('hook'), abi: abi.hook, functionName: 'feeFor', args: [a.id] } as const,
    ]),
  })
  return agents.map((a, i) => {
    const word = extra?.[2 * i]?.result as `0x${string}` | undefined
    const fee = extra?.[2 * i + 1]?.result as number | undefined
    return { ...a, price: word ? tokenPrice(word, a.token) : undefined, fee }
  })
}
export type AgentRow = ReturnType<typeof useAgents>[number]
