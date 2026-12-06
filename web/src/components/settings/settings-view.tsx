"use client";

import { CheckCircle2, CircleHelp, Lock, Send, XCircle } from "lucide-react";
import { useState, type FormEvent, type ReactNode } from "react";
import { toast } from "sonner";
import { ForecastForm } from "@/components/forecast/forecast-form";
import { PageHeader } from "@/components/herd/panel";
import { QueryState } from "@/components/herd/query-state";
import { CopyButton } from "@/components/herd/copy-button";
import { ModeBadge } from "@/components/herd/signals";
import { ConnectForm, RolePicker } from "@/components/onboarding/model-step";
import { FieldError } from "@/components/onboarding/step-frame";
import { SignOutButton } from "@/components/shell/sign-out";
import { GoLiveDialog } from "@/components/strategies/go-live-dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage } from "@/lib/api/client";
import { useBackToPaper, useConnectTelegram, useLlmConnections, useLlmRoles, useMode, useWallet } from "@/lib/api/queries";
import type { LlmConnection } from "@/lib/api/types";
import { formatQty } from "@/lib/format";
import { cn } from "@/lib/utils";
import { AgentsSection } from "./agents-section";
import { ConnectionsForm } from "./connections-form";

const SECTIONS = [
  { id: "models", title: "AI models" },
  { id: "connections", title: "Connections" },
  { id: "forecast", title: "Forecast" },
  { id: "agents", title: "Connected agents" },
  { id: "wallet", title: "Wallet" },
  { id: "telegram", title: "Telegram" },
  { id: "mode", title: "Trading mode" },
] as const;

const STATUS_ICON = { ok: CheckCircle2, failed: XCircle, untested: CircleHelp };

function Section({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="scroll-mt-20 rounded-xl border bg-card p-5">
      <h2 id={`${id}-title`} className="mb-4 font-heading text-xl font-semibold">
        {title}
      </h2>
      {children}
    </section>
  );
}

function ConnectionRow({ conn, onPick }: { conn: LlmConnection; onPick: () => void }) {
  const Icon = STATUS_ICON[conn.status ?? "untested"];
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-3">
      <div className="min-w-0">
        <p className="flex items-center gap-2 font-medium">
          <Icon aria-hidden className={cn("size-4", conn.status === "ok" ? "text-bull" : conn.status === "failed" ? "text-bear" : "text-muted-foreground")} />
          {conn.provider}
        </p>
        <p className="truncate font-mono text-xs text-muted-foreground">{conn.base_url}</p>
      </div>
      <Button variant="outline" size="sm" onClick={onPick} aria-label={`Test and pick models from ${conn.provider}`}>
        Test and pick models
      </Button>
    </li>
  );
}

function ModelsSection() {
  const connections = useLlmConnections();
  const roles = useLlmRoles();
  const [picked, setPicked] = useState<LlmConnection | null>(null);
  const [adding, setAdding] = useState(false);
  const done = () => {
    toast.success("Model roles saved.");
    setPicked(null);
  };
  return (
    <div className="space-y-5">
      {roles.data && (
        <dl className="grid max-w-xl grid-cols-2 gap-3 text-sm">
          <div className="rounded-lg bg-raised p-3">
            <dt className="text-xs text-muted-foreground">Deep model (committee)</dt>
            <dd className="font-mono">{roles.data.deep || "not set"}</dd>
          </div>
          <div className="rounded-lg bg-raised p-3">
            <dt className="text-xs text-muted-foreground">Quick model (chat)</dt>
            <dd className="font-mono">{roles.data.quick || "not set"}</dd>
          </div>
        </dl>
      )}
      <QueryState query={connections} label="model connections">
        {(list) => (
          <ul aria-label="Model connections" className="divide-y">
            {list.map((c) => (
              <ConnectionRow key={c.id} conn={c} onPick={() => setPicked(c)} />
            ))}
          </ul>
        )}
      </QueryState>
      {picked && <RolePicker key={picked.id} connection={picked} onSaved={done} />}
      {adding ? (
        <ConnectForm
          onConnected={(c) => {
            setAdding(false);
            setPicked(c);
          }}
        />
      ) : (
        <Button variant="outline" className="h-9" onClick={() => setAdding(true)}>
          Add a connection
        </Button>
      )}
    </div>
  );
}

function WalletSection() {
  const wallet = useWallet();
  return (
    <QueryState query={wallet} label="wallet">
      {(w) => (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center gap-3">
            <span className="font-mono text-lg">{w.account_id ?? "Not activated yet"}</span>
            {w.account_id && <CopyButton value={w.account_id} label="Copy account id" />}
            <span className={cn("flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs", w.locked ? "text-brass" : "text-bull")}>
              <Lock aria-hidden className="size-3" /> {w.locked ? "Locked" : "Unlocked"}
            </span>
          </div>
          <p className="font-mono text-xs break-all text-muted-foreground">{w.evm_address}</p>
          <ul aria-label="Balances" className="flex flex-wrap gap-2">
            {w.balances.map((b) => (
              <li key={b.asset} className="rounded-lg bg-raised px-3 py-2 text-sm">
                <span className="num font-semibold">{formatQty(b.amount, b.decimals)}</span> {b.asset}
              </li>
            ))}
          </ul>
          <p className="text-sm text-muted-foreground">The key stays encrypted with your master passphrase. Herdr never exports it from the dashboard.</p>
        </div>
      )}
    </QueryState>
  );
}

function TelegramSection() {
  const connect = useConnectTelegram();
  const [token, setToken] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    connect.mutate(token);
  };
  if (connect.data) {
    return (
      <p role="status" className="flex items-center gap-2 text-sm text-bull">
        <CheckCircle2 aria-hidden className="size-4" /> Connected to chat {connect.data.chat_id}. A test message is on its way.
      </p>
    );
  }
  return (
    <form onSubmit={submit} className="max-w-xl space-y-3">
      <p className="text-sm text-muted-foreground">
        Get alerts and approve trades from your phone. Create a bot with @BotFather, paste its token, then send the bot any message.
      </p>
      <div className="space-y-1.5">
        <Label htmlFor="telegram-token">Bot token</Label>
        <Input id="telegram-token" type="password" autoComplete="off" className="h-10 font-mono" placeholder="123456:ABC-…" value={token} onChange={(e) => setToken(e.target.value)} />
      </div>
      {connect.isError && <FieldError id="telegram-error">{errorMessage(connect.error)}</FieldError>}
      <Button type="submit" variant="outline" className="h-10" disabled={!token || connect.isPending}>
        <Send aria-hidden /> {connect.isPending ? "Connecting…" : "Connect and send a test"}
      </Button>
    </form>
  );
}

function ModeSection() {
  const mode = useMode();
  const back = useBackToPaper();
  const live = mode.data?.current === "live";
  return (
    <div className="flex flex-wrap items-center justify-between gap-4">
      <div className="flex items-center gap-3">
        <ModeBadge mode={mode.data?.current} />
        <p className="text-sm text-muted-foreground">{live ? "Real orders go to Hedera mainnet." : "Virtual money on live mainnet prices."}</p>
      </div>
      <div className="flex flex-wrap gap-2">
        {live ? (
          <Button variant="outline" disabled={back.isPending} onClick={() => back.mutate(undefined, { onSuccess: () => toast.success("Back in paper mode."), onError: (e) => toast.error(errorMessage(e)) })}>
            Back to paper
          </Button>
        ) : (
          <GoLiveDialog trigger={<Button variant="outline" className="border-bear/50 text-bear">Switch to live</Button>} />
        )}
        <SignOutButton />
      </div>
    </div>
  );
}

const BODIES: Record<(typeof SECTIONS)[number]["id"], () => ReactNode> = {
  models: () => <ModelsSection />,
  connections: () => <ConnectionsForm />,
  forecast: () => <ForecastForm onSaved={() => toast.success("Forecast settings saved.")} />,
  agents: () => <AgentsSection />,
  wallet: () => <WalletSection />,
  telegram: () => <TelegramSection />,
  mode: () => <ModeSection />,
};

export function SettingsView() {
  return (
    <>
      <PageHeader title="Settings" description="Models, forecasting, the agents you let in, your wallet and where alerts go." />
      <div className="grid gap-8 lg:grid-cols-[11rem_minmax(0,1fr)]">
        <nav aria-label="Settings sections" className="hidden lg:block">
          <ul className="sticky top-20 space-y-1 text-sm">
            {SECTIONS.map((s) => (
              <li key={s.id}>
                <a href={`#${s.id}`} className="block rounded-md px-3 py-1.5 text-muted-foreground hover:bg-raised hover:text-foreground">
                  {s.title}
                </a>
              </li>
            ))}
          </ul>
        </nav>
        <div className="min-w-0 space-y-6">
          {SECTIONS.map((s) => (
            <Section key={s.id} id={s.id} title={s.title}>
              {BODIES[s.id]()}
            </Section>
          ))}
        </div>
      </div>
    </>
  );
}
