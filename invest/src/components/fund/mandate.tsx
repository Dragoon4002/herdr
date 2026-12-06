import type { Fund } from "@/lib/reads";
import { usdc } from "@/config/chain";
import { formatAmount, formatPercent } from "@/lib/format";
import { Panel } from "@/components/fund-bits";

export function Mandate({ fund }: { fund: Fund }) {
  return (
    <Panel title="Mandate" id="mandate">
      <p className="-mt-2 mb-4 text-sm text-muted-foreground">Limits the vault contract enforces on every AI trade.</p>
      <dl className="space-y-3 text-sm">
        <div className="flex justify-between gap-4">
          <dt className="text-muted-foreground">Max trade size</dt>
          <dd className="num font-medium">{formatPercent(fund.maxTradeBps / 10_000, 0)} of NAV</dd>
        </div>
        <div className="flex justify-between gap-4">
          <dt className="text-muted-foreground">Fund size cap</dt>
          <dd className="num font-medium">{fund.tvlCap === 0n ? "No cap" : `${formatAmount(fund.tvlCap, usdc.decimals, 0)} hUSDC`}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Allowed assets</dt>
          <dd className="mt-2 flex flex-wrap gap-1.5">
            {fund.allowedAssets.length === 0
              ? <span className="text-muted-foreground">None listed</span>
              : fund.allowedAssets.map((a) => <span key={a.address} className="rounded-md bg-muted px-2 py-0.5 font-medium">{a.symbol}</span>)}
          </dd>
        </div>
      </dl>
    </Panel>
  );
}
