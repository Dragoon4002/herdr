"use client";

import { useState, type ReactNode } from "react";
import { Panel } from "@/components/fund-bits";
import { useHyperliquidMids } from "@/hooks/use-hyperliquid-mids";
import { formatUsd, formatUsdE8 } from "@/lib/format";
import { liveMarks, sourceOf } from "@/lib/live-marks";
import type { Fund } from "@/lib/reads";
import { cn } from "@/lib/utils";

const pxFmt = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
  maximumSignificantDigits: 6,
});

// Previous value lives in state so the flash direction is known during render.
function Flash({ value, children }: { value: number; children: ReactNode }) {
  const [prev, setPrev] = useState(value);
  const [dir, setDir] = useState<"up" | "down" | null>(null);
  if (value !== prev) {
    setDir(value > prev ? "up" : "down");
    setPrev(value);
  }
  return (
    <span key={value} className={cn("-mx-1 rounded px-1", dir === "up" && "flash-up", dir === "down" && "flash-down")}>
      {children}
    </span>
  );
}

function NavFigures({ fund, estimate, live }: { fund: Fund; estimate: number; live: boolean }) {
  return (
    <dl className="num grid grid-cols-2 gap-4 pb-4">
      <div>
        <dt className="text-sm text-muted-foreground">Live estimate (Hyperliquid)</dt>
        <dd className="mt-1 text-2xl font-light">{live ? <Flash value={estimate}>{formatUsd(estimate)}</Flash> : "Connecting…"}</dd>
      </div>
      <div>
        <dt className="text-sm text-muted-foreground">On-chain NAV (oracle)</dt>
        <dd className="mt-1 text-2xl font-light">{formatUsdE8(fund.navUsd)}</dd>
      </div>
    </dl>
  );
}

export function LiveMarks({ fund }: { fund: Fund }) {
  const mids = useHyperliquidMids(
    fund.holdings
      .filter((h) => h.balance > 0n)
      .map((h) => sourceOf(h.symbol))
      .filter(Boolean),
  );
  const { marks, navEstimate } = liveMarks(fund, mids);
  const rows = marks.filter((m) => m.valueUsd > 0 || m.oracleUsd > 0);
  if (!rows.length) return null;
  return (
    <Panel title="Marked to market" id="live-marks" action={<span className="text-sm text-muted-foreground">Estimate only; settlement uses the oracle</span>}>
      <NavFigures fund={fund} estimate={navEstimate} live={Object.keys(mids).length > 0} />
      <div className="-mx-5 overflow-x-auto px-5 sm:-mx-6 sm:px-6">
        <table className="num w-full min-w-[420px] text-sm">
          <thead>
            <tr className="border-b text-left text-muted-foreground">
              <th scope="col" className="py-2 font-normal">
                Asset
              </th>
              <th scope="col" className="py-2 text-right font-normal">
                Live price
              </th>
              <th scope="col" className="py-2 text-right font-normal">
                Live value
              </th>
              <th scope="col" className="py-2 text-right font-normal">
                Oracle value
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((m) => (
              <tr key={m.symbol} className="border-b last:border-0">
                <th scope="row" className="py-2.5 text-left font-medium">
                  {m.symbol}
                </th>
                <td className="py-2.5 text-right">{m.px === undefined ? "—" : <Flash value={m.px}>{pxFmt.format(m.px)}</Flash>}</td>
                <td className="py-2.5 text-right">
                  <Flash value={m.valueUsd}>{formatUsd(m.valueUsd)}</Flash>
                </td>
                <td className="py-2.5 text-right text-muted-foreground">{formatUsd(m.oracleUsd)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Panel>
  );
}
