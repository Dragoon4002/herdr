"use client";

import { CreateFundWizard } from "@/components/fund/create-fund-wizard";
import { scanUrl } from "@/components/fund/fund-panels";
import { ErrorBlock, SkeletonRows } from "@/components/herd/query-state";
import { HashScanLink } from "@/components/herd/signals";
import { Button } from "@/components/ui/button";
import { ApiError } from "@/lib/api/client";
import { useFund } from "@/lib/api/queries";
import { shortId } from "@/lib/format";
import { StepFrame } from "./step-frame";

const DESK_OFF = "fund_unavailable";

export function FundStep({ onDone }: { onDone: () => void }) {
  const fund = useFund();
  const skip = (
    <Button variant="ghost" className="h-10" onClick={onDone}>
      Skip, I’ll create it later on the Vault page
    </Button>
  );

  if (fund.isPending) return <SkeletonRows rows={3} />;
  if (fund.isError && fund.error instanceof ApiError && fund.error.code === DESK_OFF) {
    return (
      <StepFrame title="Connect your executor key" description="The fund desk signs on Hedera testnet with the bench’s executor key, which isn’t set on this server." footer={skip}>
        <ol className="max-w-[62ch] list-decimal space-y-2 pl-5 text-sm">
          <li>Create an ECDSA testnet account at portal.hedera.com and copy its hex private key.</li>
          <li>
            Add <code className="num">HEDERA_TESTNET_OPERATOR_KEY=0x…</code> to <code className="num">.env</code> next to the compose file.
          </li>
          <li>
            Restart the executor: <code className="num">docker compose -f deploy/docker-compose.yml up -d executor</code>, then reload this page.
          </li>
        </ol>
      </StepFrame>
    );
  }
  if (fund.isError) {
    return (
      <StepFrame title="Create your fund" description="We couldn’t reach the fund desk." footer={skip}>
        <ErrorBlock label="your fund" error={fund.error} onRetry={() => fund.refetch()} />
      </StepFrame>
    );
  }
  if (fund.data) {
    const f = fund.data;
    return (
      <StepFrame
        title={`${f.name || "Your fund"} is registered`}
        description="The vault is live on Hedera testnet and the AI identity is published. Investors can find it on Herdr Invest."
        footer={<Button className="h-10" onClick={onDone}>Continue</Button>}
      >
        <dl className="grid max-w-xl gap-3 text-sm sm:grid-cols-[140px_1fr]">
          <dt className="text-muted-foreground">Vault</dt>
          <dd className="flex items-center gap-2"><span className="num">{shortId(f.vault)}</span><HashScanLink href={scanUrl(f, "contract", f.vault)} /></dd>
          <dt className="text-muted-foreground">Executor</dt>
          <dd className="flex items-center gap-2"><span className="num">{shortId(f.executor)}</span><HashScanLink href={scanUrl(f, "account", f.executor)} /></dd>
          {f.decisionsTopic && (
            <>
              <dt className="text-muted-foreground">Decision log</dt>
              <dd className="flex items-center gap-2"><span className="num">{f.decisionsTopic}</span><HashScanLink href={scanUrl(f, "topic", f.decisionsTopic)} /></dd>
            </>
          )}
        </dl>
      </StepFrame>
    );
  }
  return (
    <div className="space-y-4">
      <CreateFundWizard onFinished={onDone} />
      <div className="mx-auto flex max-w-3xl justify-end">{skip}</div>
    </div>
  );
}
