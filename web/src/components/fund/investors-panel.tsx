"use client";

import { CheckCircle2, Loader2, UserPlus, X } from "lucide-react";
import { useState } from "react";
import { ErrorBlock, QueryState, SkeletonRows } from "@/components/herd/query-state";
import { HashScanLink } from "@/components/herd/signals";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useFundInvestors, useSetInvestor } from "@/lib/api/queries";
import type { Fund } from "@/lib/api/types";
import { shortId } from "@/lib/format";
import { SidePanel, scanUrl } from "./fund-panels";

const ADDRESS_RE = /^0x[0-9a-fA-F]{40}$/;

export function InvestorsPanel({ fund }: { fund: Fund }) {
  const investors = useFundInvestors();
  const setInvestor = useSetInvestor();
  const [address, setAddress] = useState("");
  const trimmed = address.trim();
  const invalid = trimmed !== "" && !ADDRESS_RE.test(trimmed);
  const busyFor = setInvestor.isPending ? setInvestor.variables?.address.toLowerCase() : undefined;

  function add(e: React.FormEvent) {
    e.preventDefault();
    if (!ADDRESS_RE.test(trimmed)) return;
    setInvestor.mutate({ address: trimmed, allowed: true }, { onSuccess: () => setAddress("") });
  }

  return (
    <SidePanel title="Investors">
      <p className="mt-1 text-xs leading-5 text-muted-foreground">Only these wallets can deposit. Removed investors can still redeem or exit.</p>
      <form onSubmit={add} className="mt-3 flex gap-2">
        <Input
          aria-label="Investor wallet address"
          aria-invalid={invalid}
          placeholder="0x… wallet address"
          value={address}
          onChange={(e) => setAddress(e.target.value)}
          className="num h-9 rounded-full px-3"
        />
        <Button type="submit" className="h-9" disabled={!ADDRESS_RE.test(trimmed) || setInvestor.isPending}>
          {setInvestor.isPending && setInvestor.variables?.allowed ? <Loader2 aria-hidden className="animate-spin" /> : <UserPlus aria-hidden />} Add
        </Button>
      </form>
      {invalid && <p className="mt-1.5 text-xs text-bear">Enter a 0x address with 40 hex characters.</p>}
      <div aria-live="polite" className="mt-3 empty:hidden">
        {setInvestor.isSuccess && !setInvestor.isPending && (
          <p className="flex flex-wrap items-center gap-2 text-sm text-bull">
            <CheckCircle2 aria-hidden className="size-4" />
            {shortId(setInvestor.data.investor)} {setInvestor.data.allowed ? "added" : "removed"}.
            <HashScanLink href={setInvestor.data.tx_url} label="View transaction" />
          </p>
        )}
        {setInvestor.isError && <ErrorBlock label="the allowlist update" error={setInvestor.error} />}
      </div>
      <QueryState query={investors} label="investors" skeleton={<SkeletonRows rows={2} />}>
        {(list) => (
          <ul aria-label="Allowlisted wallets" className="mt-3 divide-y border-t">
            {list.map((a) => {
              const isManager = a.toLowerCase() === fund.manager.toLowerCase();
              return (
                <li key={a} className="flex items-center gap-2 py-2.5 text-sm">
                  <HashScanLink href={scanUrl(fund, "account", a)} label={shortId(a)} />
                  {isManager && <span className="text-xs text-muted-foreground">manager</span>}
                  {!isManager && (
                    <Button
                      variant="ghost"
                      size="sm"
                      className="ml-auto"
                      aria-label={`Remove ${a}`}
                      disabled={setInvestor.isPending}
                      onClick={() => setInvestor.mutate({ address: a, allowed: false })}
                    >
                      {busyFor === a.toLowerCase() ? <Loader2 aria-hidden className="animate-spin" /> : <X aria-hidden />} Remove
                    </Button>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </QueryState>
    </SidePanel>
  );
}
