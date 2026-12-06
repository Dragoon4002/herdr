"use client";

import type { ReactNode } from "react";
import { toast } from "sonner";
import { ForecastForm } from "@/components/forecast/forecast-form";
import { PageHeader } from "@/components/herd/panel";
import { AgentsSection } from "./agents-section";
import { ConnectionsForm } from "./connections-form";
import { ModeSection } from "./mode-section";
import { ModelsSection } from "./models-section";
import { TelegramSection } from "./telegram-section";
import { WalletSection } from "./wallet-section";

const SECTIONS: { id: string; title: string; body: () => ReactNode }[] = [
  { id: "models", title: "AI models", body: () => <ModelsSection /> },
  { id: "connections", title: "Connections", body: () => <ConnectionsForm /> },
  { id: "forecast", title: "Forecast", body: () => <ForecastForm onSaved={() => toast.success("Forecast settings saved.")} /> },
  { id: "agents", title: "Connected agents", body: () => <AgentsSection /> },
  { id: "wallet", title: "Wallet", body: () => <WalletSection /> },
  { id: "telegram", title: "Telegram", body: () => <TelegramSection /> },
  { id: "mode", title: "Trading mode", body: () => <ModeSection /> },
];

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
              {s.body()}
            </Section>
          ))}
        </div>
      </div>
    </>
  );
}
