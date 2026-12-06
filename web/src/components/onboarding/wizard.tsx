"use client";

import { Check } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Logo } from "@/components/shell/nav";
import { useStored } from "@/hooks/use-stored";
import { PREF } from "@/lib/prefs";
import { cn } from "@/lib/utils";
import { AssociateStep } from "./associate-step";
import { ConnectionsStep } from "./connections-step";
import { FinishStep } from "./finish-step";
import { ForecastStep } from "./forecast-step";
import { ModelStep } from "./model-step";
import { PassphraseStep } from "./passphrase-step";
import { RiskStep } from "./risk-step";
import { WalletStep } from "./wallet-step";
import { WatchlistStep } from "./watchlist-step";

const STEPS = [
  { id: "passphrase", label: "Passphrase" },
  { id: "model", label: "AI model" },
  { id: "forecast", label: "Forecasting", optional: true },
  { id: "wallet", label: "Wallet" },
  { id: "connections", label: "Connections", optional: true },
  { id: "associate", label: "Token access", optional: true },
  { id: "risk", label: "Risk" },
  { id: "watchlist", label: "Watchlist" },
  { id: "finish", label: "Paper trading" },
] as const;

// The passphrase lives only in memory, so a reload before the wallet exists restarts from the top.
const FIRST_RESUMABLE = STEPS.findIndex((s) => s.id === "connections");

function Progress({ current }: { current: number }) {
  return (
    <ol aria-label="Setup progress" className="space-y-1">
      {STEPS.map((s, i) => {
        const done = i < current;
        const active = i === current;
        return (
          <li key={s.id} aria-current={active ? "step" : undefined} className={cn("flex items-center gap-3 rounded-lg px-2 py-2 text-sm", active && "bg-raised")}>
            <span
              className={cn(
                "num grid size-6 shrink-0 place-items-center rounded-full border text-xs",
                done && "border-bull bg-bull text-[#05221a]",
                active && "border-brass text-brass",
                !done && !active && "text-muted-foreground",
              )}
            >
              {done ? <Check aria-label="done" className="size-3.5" /> : i + 1}
            </span>
            <span className={cn(active ? "font-medium" : "text-muted-foreground")}>{s.label}</span>
            {"optional" in s && <span className="ml-auto text-xs text-muted-foreground">optional</span>}
          </li>
        );
      })}
    </ol>
  );
}

export function SetupWizard() {
  const router = useRouter();
  const [savedStep, setSavedStep] = useStored(PREF.setupStep, 0);
  const [ownAgent, setOwnAgent] = useStored(PREF.ownAgent, false);
  const [passphrase, setPassphrase] = useState("");
  const step = passphrase || savedStep >= FIRST_RESUMABLE ? savedStep : 0;
  const next = () => setSavedStep(Math.min(step + 1, STEPS.length - 1));

  const screens: Record<(typeof STEPS)[number]["id"], React.ReactNode> = {
    passphrase: (
      <PassphraseStep
        onDone={(p) => {
          setPassphrase(p);
          setSavedStep(1);
        }}
      />
    ),
    model: (
      <ModelStep
        onDone={(own) => {
          setOwnAgent(own);
          next();
        }}
      />
    ),
    forecast: <ForecastStep onDone={next} />,
    wallet: <WalletStep passphrase={passphrase} onDone={next} />,
    connections: <ConnectionsStep onDone={next} />,
    associate: <AssociateStep onDone={next} />,
    risk: <RiskStep onDone={next} />,
    watchlist: <WatchlistStep onDone={next} />,
    finish: (
      <FinishStep
        ownAgent={ownAgent}
        onFinish={() => {
          setSavedStep(0);
          router.push("/");
        }}
      />
    ),
  };

  return (
    <div className="grid min-h-dvh grid-rows-[auto_1fr] lg:grid-cols-[300px_minmax(0,1fr)] lg:grid-rows-none">
      <aside className="border-b bg-card/50 p-5 lg:border-r lg:border-b-0 lg:p-7">
        <Logo />
        <p className="mt-6 hidden text-sm text-muted-foreground lg:block">Set up takes about five minutes. Nothing costs money without asking you first.</p>
        <div className="mt-6 hidden lg:block">
          <Progress current={step} />
        </div>
        <div className="mt-4 lg:hidden">
          <p className="text-sm text-muted-foreground">
            Step {step + 1} of {STEPS.length}: <span className="text-foreground">{STEPS[step].label}</span>
          </p>
          <div className="mt-2 h-1 rounded-full bg-raised" aria-hidden>
            <div className="h-1 rounded-full bg-brass transition-[width] duration-300" style={{ width: `${((step + 1) / STEPS.length) * 100}%` }} />
          </div>
        </div>
      </aside>
      <main className="contour px-5 py-8 sm:px-10 lg:px-14 lg:py-14">
        <div key={STEPS[step].id} className="mx-auto h-full max-w-4xl">
          {screens[STEPS[step].id]}
        </div>
      </main>
    </div>
  );
}
