"use client";

import type { Fund } from "@/lib/reads";
import { useLiveFund } from "@/hooks/use-hyperliquid-mids";
import { formatAmount, formatPercent, formatUsd } from "@/lib/format";
import { AllocationBar, allocation, Panel, TokenLogo } from "@/components/fund-bits";
import { EmptyNote } from "@/components/states";

export function Holdings({ fund }: { fund: Fund }) {
  const { holdings, live } = useLiveFund(fund);
  const slices = allocation(holdings);
  const bySymbol = new Map(holdings.map((h) => [h.symbol, h]));
  return (
    <Panel title="Holdings" id="holdings" action={<span className="text-sm text-muted-foreground">{live ? "Live prices" : "Connecting to live prices…"}</span>}>
      {slices.length === 0 ? (
        <EmptyNote title="Nothing held yet">The vault fills after the first settlement turns pending deposits into shares.</EmptyNote>
      ) : (
        <>
          <AllocationBar slices={slices} className="h-3" />
          <div className="-mx-5 mt-5 overflow-x-auto sm:-mx-6">
            <table className="w-full min-w-[460px] text-sm">
              <thead>
                <tr className="border-b text-left text-muted-foreground">
                  <th scope="col" className="py-2 pl-5 font-normal sm:pl-6">Asset</th>
                  <th scope="col" className="py-2 text-right font-normal">Balance</th>
                  <th scope="col" className="py-2 text-right font-normal">Value</th>
                  <th scope="col" className="py-2 pr-5 text-right font-normal sm:pr-6">Weight</th>
                </tr>
              </thead>
              <tbody className="num">
                {slices.map((s) => {
                  const h = bySymbol.get(s.symbol)!;
                  return (
                    <tr key={s.symbol} className="border-b last:border-0">
                      <th scope="row" className="py-3 pl-5 text-left font-medium sm:pl-6">
                        <span className="flex items-center gap-2.5">
                          <span className="size-2.5 shrink-0 rounded-sm" style={{ background: s.color }} aria-hidden="true" />
                          <TokenLogo symbol={s.symbol} />
                          {s.symbol}
                          <span className="text-xs font-normal capitalize text-muted-foreground">{h.kind}</span>
                        </span>
                      </th>
                      <td className="py-3 text-right">{formatAmount(h.balance, h.decimals)}</td>
                      <td className="py-3 text-right">{formatUsd(s.valueUsd)}</td>
                      <td className="py-3 pr-5 text-right sm:pr-6">{formatPercent(s.weight)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      )}
    </Panel>
  );
}
