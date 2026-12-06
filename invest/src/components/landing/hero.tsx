import { Check, DoorOpen, Lock, ScrollText, X } from "lucide-react";

const GUARANTEES = [
  { icon: Lock, title: "AI can trade, never withdraw", body: "The vault has no function that moves money out to the manager or the AI." },
  { icon: ScrollText, title: "Every decision on Hedera", body: "Each verdict, trade and settlement is written to a public HCS topic." },
  { icon: DoorOpen, title: "Exit anytime", body: "Emergency exit hands you your share of every holding, even if the fund is paused." },
];

const RULES: { who: string; action: string; allowed: boolean }[] = [
  { who: "You", action: "Deposit hUSDC", allowed: true },
  { who: "You", action: "Redeem shares", allowed: true },
  { who: "You", action: "Emergency exit, in kind", allowed: true },
  { who: "AI", action: "Swap within the mandate", allowed: true },
  { who: "AI", action: "Trade above max trade size", allowed: false },
  { who: "AI", action: "Withdraw to any wallet", allowed: false },
  { who: "Manager", action: "Withdraw to any wallet", allowed: false },
];

function RulesCard() {
  return (
    <figure className="rounded-2xl border border-pine-700 bg-pine-900/80 p-5 shadow-[0_30px_80px_-30px_rgba(0,0,0,0.6)] backdrop-blur sm:p-6">
      <figcaption className="flex items-baseline justify-between gap-3 border-b border-pine-700 pb-3">
        <span className="font-heading text-lg font-semibold text-bone">What the vault contract allows</span>
        <span className="text-xs text-lichen">enforced on-chain</span>
      </figcaption>
      <table className="mt-2 w-full text-sm">
        <caption className="sr-only">Who can do what with fund money</caption>
        <thead className="sr-only">
          <tr><th scope="col">Who</th><th scope="col">Action</th><th scope="col">Allowed</th></tr>
        </thead>
        <tbody>
          {RULES.map((r) => (
            <tr key={`${r.who}-${r.action}`} className="border-b border-pine-800 last:border-0">
              <td className="w-20 py-2.5 pr-2 text-lichen">{r.who}</td>
              <td className={r.allowed ? "py-2.5 text-bone" : "py-2.5 text-lichen line-through decoration-bear/70"}>{r.action}</td>
              <td className="w-8 py-2.5 text-right">
                {r.allowed ? (
                  <Check className="ml-auto size-4 text-[#4fd1a0]" aria-label="Allowed" />
                ) : (
                  <X className="ml-auto size-4 text-[#f2707c]" aria-label="Not possible" />
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}

export function Hero() {
  return (
    <section className="contour relative overflow-hidden bg-pine text-bone">
      <div className="mx-auto grid max-w-6xl gap-12 px-4 pb-16 pt-14 sm:px-6 lg:grid-cols-[1.15fr_1fr] lg:items-center lg:pb-24 lg:pt-20">
        <div>
          <h1 className="max-w-[16ch] text-[2.6rem] font-semibold leading-[1.04] sm:text-6xl">
            Invest in AI-run funds you can verify
          </h1>
          <p className="mt-5 max-w-[52ch] text-lg text-lichen">
            Each fund is a Hedera vault traded by an AI committee. You hold the exit; the AI only holds a trading key.
          </p>
          <ul className="mt-10 grid gap-5 sm:grid-cols-3">
            {GUARANTEES.map(({ icon: Icon, title, body }) => (
              <li key={title} className="border-l-2 border-brass pl-3.5">
                <Icon className="size-5 text-brass" aria-hidden="true" />
                <p className="mt-2 font-medium leading-snug text-bone">{title}</p>
                <p className="mt-1 text-sm text-lichen">{body}</p>
              </li>
            ))}
          </ul>
        </div>
        <RulesCard />
      </div>
    </section>
  );
}
