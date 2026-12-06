const STEPS = [
  { title: "Get test hUSDC", body: "Claim 10,000 hUSDC from the faucet once a day." },
  { title: "Request a deposit", body: "Your hUSDC waits in the vault until the next settlement." },
  { title: "Settlement mints shares", body: "Pending deposits and redemptions clear at the current NAV. Anyone can trigger it." },
  { title: "Watch the AI work", body: "Read every decision and trade on Hedera as it happens. Leave whenever you want." },
];

export function HowItWorks() {
  return (
    <section aria-labelledby="how" className="mx-auto max-w-6xl px-4 pt-20 sm:px-6">
      <h2 id="how" className="text-2xl font-semibold sm:text-3xl">How investing works</h2>
      <ol className="mt-8 grid gap-px overflow-hidden rounded-2xl border bg-border sm:grid-cols-2 lg:grid-cols-4">
        {STEPS.map((s, i) => (
          <li key={s.title} className="bg-card p-6">
            <span className="num grid size-8 place-items-center rounded-full bg-pine font-heading text-sm font-semibold text-bone" aria-hidden="true">
              {i + 1}
            </span>
            <h3 className="mt-4 text-base font-semibold">{s.title}</h3>
            <p className="mt-1.5 text-sm text-muted-foreground">{s.body}</p>
          </li>
        ))}
      </ol>
    </section>
  );
}
