import { CheckCircle2 } from "lucide-react";
import type { Wallet } from "@/lib/api/types";
import { formatQty } from "@/lib/format";

export function Balances({ wallet }: { wallet: Wallet }) {
  return (
    <div className="max-w-xl rounded-xl border border-bull/40 bg-bull/5 p-4">
      <p className="flex items-center gap-2 font-medium text-bull">
        <CheckCircle2 aria-hidden className="size-4" /> Account {wallet.account_id} is ready
      </p>
      <ul className="mt-2 flex flex-wrap gap-x-6 gap-y-1 text-sm">
        {wallet.balances.map((b) => (
          <li key={b.asset} className="num">
            {formatQty(b.amount, b.decimals)} {b.asset}
          </li>
        ))}
      </ul>
    </div>
  );
}
