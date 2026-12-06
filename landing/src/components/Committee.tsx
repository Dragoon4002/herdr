import { Reveal, SectionHead } from "./ui";

const stages = [
  { stage: "Analysts", agents: ["Market", "News", "Fundamentals", "Sentiment"], desc: "Four analysts read prices, headlines, filings and social flow, and each writes a report." },
  { stage: "Debate", agents: ["Bull", "Bear"], desc: "A bull and a bear argue the case in rounds, then a research lead calls the winner." },
  { stage: "Forecast", agents: ["Kronos"], desc: "A time-series foundation model projects the price path the debate has to respect." },
  { stage: "Risk team", agents: ["Aggressive", "Neutral", "Conservative"], desc: "Three risk views size the trade, then a hard risk gate checks caps and limits." },
  { stage: "Decision", agents: ["Portfolio manager"], desc: "The PM signs the order. Manager approval, the risk gate and a kill switch sit on top." },
];

export default function Committee() {
  return (
    <section id="committee" className="scroll-mt-20 px-6 py-24">
      <div className="mx-auto max-w-6xl">
        <SectionHead eyebrow="The AI committee" title="Not one model. A whole investment committee." sub="Every trade passes through the same five stages a real desk uses, and the full transcript goes on-chain." />
        <Reveal>
        <ol className="divide-y rounded-2xl border">
          {stages.map((s, i) => (
              <li key={s.stage} className="grid grid-cols-1 gap-4 p-6 md:grid-cols-[64px_200px_1fr_auto] md:items-center md:gap-8 md:p-7">
                <span className="font-mono text-xs text-muted-foreground">0{i + 1}</span>
                <h3 className="text-xl text-foreground">{s.stage}</h3>
                <p className="text-sm leading-relaxed text-muted-foreground">{s.desc}</p>
                <div className="flex flex-wrap gap-1.5 md:justify-end">
                  {s.agents.map((a) => (
                    <span key={a} className="rounded-full border border-input bg-card/60 px-2.5 py-1 font-mono text-[11px] text-foreground/80">
                      {a}
                    </span>
                  ))}
                </div>
              </li>
          ))}
        </ol>
        </Reveal>
      </div>
    </section>
  );
}
