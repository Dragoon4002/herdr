import { Reveal, SectionHead } from "./ui";

const pains = [
  { stat: "Trust me", title: "Small managers can't prove anything", desc: "An independent manager has a track record in a spreadsheet and a promise. Investors have no way to check either." },
  { stat: "Full custody", title: "Handing over money means handing over control", desc: "Today a manager who can trade your money can also move it. One bad actor, and it's gone." },
  { stat: "Black box", title: "AI trading is unexplainable", desc: "When a model trades, nobody can see why. No reasoning, no audit trail, no way to tell skill from luck." },
];

export default function Problem() {
  return (
    <section className="px-6 py-24">
      <div className="mx-auto max-w-6xl">
        <SectionHead eyebrow="The problem" title="Emerging managers ask investors for blind trust." />
        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
          {pains.map((p, i) => (
            <Reveal key={p.title} delay={i * 0.08}>
              <div className="flex h-full flex-col rounded-2xl border bg-card/60 p-7">
                <span className="font-mono text-xs uppercase tracking-[0.14em] text-destructive">{p.stat}</span>
                <h3 className="mt-8 text-xl leading-snug text-foreground">{p.title}</h3>
                <p className="mt-3 text-sm leading-relaxed text-muted-foreground">{p.desc}</p>
              </div>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}
