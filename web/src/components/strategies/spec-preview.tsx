import type { StrategySpec } from "@/lib/api/types";
import { describeGroup } from "@/lib/spec";

function Rule({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="relative border-l-2 border-brass/50 pl-4">
      <span aria-hidden className="absolute top-1.5 -left-[5px] size-2 rounded-full bg-brass" />
      <p className="text-sm font-semibold">{title}</p>
      <div className="mt-1 text-sm text-muted-foreground">{children}</div>
    </div>
  );
}

function Conditions({ group }: { group: Record<string, unknown> }) {
  const { joiner, items } = describeGroup(group);
  return (
    <>
      When {joiner}:
      <ul className="mt-1 space-y-0.5">
        {items.map((c) => (
          <li key={c} className="font-mono text-foreground">
            {c}
          </li>
        ))}
      </ul>
    </>
  );
}

export function SpecPreview({ spec }: { spec: StrategySpec }) {
  const exit = spec.exit as Record<string, unknown>;
  return (
    <div className="space-y-4">
      <Rule title="Trade">
        {spec.assets.join(", ")} on {spec.venue}, {spec.timeframe} candles
      </Rule>
      <Rule title="Indicators">
        {Object.entries(spec.indicators)
          .map(([name, i]) => `${name} = ${i.type}(${Object.values(i.params).join(", ")})`)
          .join("; ")}
      </Rule>
      <Rule title="Buy">
        <Conditions group={spec.entry as Record<string, unknown>} />
      </Rule>
      <Rule title="Sell">
        <Conditions group={exit} />
        {Boolean(exit.stop || exit.target) && (
          <p className="mt-1">
            {exit.stop ? `Stop ${String(exit.stop)}` : ""}
            {exit.stop && exit.target ? ", " : ""}
            {exit.target ? `target ${String(exit.target)}` : ""}
          </p>
        )}
      </Rule>
      <Rule title="Size">{spec.sizing.type === "risk_pct" ? `Risk ${spec.sizing.value}% of equity per trade` : `$${spec.sizing.value} per trade`}</Rule>
      {(spec.filters?.forecast_p_up_gte || spec.require_committee) && (
        <Rule title="Filters">
          {spec.filters?.forecast_p_up_gte && `Only when Kronos p(up) ≥ ${spec.filters.forecast_p_up_gte}. `}
          {spec.require_committee && "Every signal goes to the committee first."}
        </Rule>
      )}
    </div>
  );
}
