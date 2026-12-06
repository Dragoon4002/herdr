import { cn } from "@/lib/utils";

interface Persona {
  initials: string;
  tone: string;
}

const PERSONAS: Record<string, Persona> = {
  technical: { initials: "TA", tone: "bg-sky-500/15 text-sky-300 ring-sky-400/30" },
  news: { initials: "NW", tone: "bg-indigo-500/15 text-indigo-300 ring-indigo-400/30" },
  onchain: { initials: "OC", tone: "bg-cyan-500/15 text-cyan-300 ring-cyan-400/30" },
  derivatives: { initials: "DV", tone: "bg-blue-500/15 text-blue-300 ring-blue-400/30" },
  bull: { initials: "BU", tone: "bg-emerald-500/15 text-emerald-300 ring-emerald-400/30" },
  bear: { initials: "BE", tone: "bg-rose-500/15 text-rose-300 ring-rose-400/30" },
  trader: { initials: "TR", tone: "bg-amber-500/15 text-amber-300 ring-amber-400/30" },
  pm: { initials: "PM", tone: "bg-brass/20 text-brass ring-brass/40" },
  manager: { initials: "MG", tone: "bg-brass/20 text-brass ring-brass/40" },
};
const RISK: Persona = { initials: "RK", tone: "bg-violet-500/15 text-violet-300 ring-violet-400/30" };
const LEGEND: Persona = { initials: "LG", tone: "bg-yellow-500/10 text-yellow-200 ring-yellow-300/30" };
const FALLBACK: Persona = { initials: "AI", tone: "bg-white/5 text-muted-foreground ring-white/10" };

export function personaOf(agent: string): Persona {
  if (PERSONAS[agent]) return PERSONAS[agent];
  if (agent.startsWith("risk_")) return { ...RISK, initials: `R${agent.charAt(5).toUpperCase()}` };
  if (agent.startsWith("legend_")) return { ...LEGEND, initials: `L${agent.charAt(7).toUpperCase()}` };
  return FALLBACK;
}

export function AgentAvatar({ agent, className }: { agent: string; className?: string }) {
  const { initials, tone } = personaOf(agent);
  return (
    <span aria-hidden className={cn("grid size-9 shrink-0 place-items-center rounded-full text-[0.7rem] tracking-wide ring-1", tone, className)}>
      {initials}
    </span>
  );
}
