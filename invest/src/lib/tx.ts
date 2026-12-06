import { toFunctionSelector } from "viem";

export type TxState =
  | { status: "idle" }
  | { status: "signing"; step: number; total: number; label: string }
  | { status: "confirming"; step: number; total: number; label: string; hash: string }
  | { status: "success"; hash: string }
  | { status: "error"; message: string; hash?: string };

export type TxEvent =
  | { type: "sign"; step: number; total: number; label: string }
  | { type: "submitted"; hash: string }
  | { type: "confirmed" }
  | { type: "fail"; error: unknown }
  | { type: "reset" };

export const idleTx: TxState = { status: "idle" };

export function txReducer(state: TxState, event: TxEvent): TxState {
  switch (event.type) {
    case "sign":
      return { status: "signing", step: event.step, total: event.total, label: event.label };
    case "submitted":
      return state.status === "signing" ? { ...state, status: "confirming", hash: event.hash } : state;
    case "confirmed":
      if (state.status !== "confirming") return state;
      return state.step === state.total ? { status: "success", hash: state.hash } : state;
    case "fail":
      if (state.status === "idle" || state.status === "success") return state;
      return { status: "error", message: humanizeError(event.error), hash: "hash" in state ? state.hash : undefined };
    case "reset":
      return idleTx;
  }
}

export function isBusy(state: TxState): boolean {
  return state.status === "signing" || state.status === "confirming";
}

export const STALE_PRICE_MESSAGE =
  "Prices refresh at the desk's next settlement (hourly). Your request is queued; you can always use Emergency exit.";

// Raw revert data may come back undecoded from the RPC, so match the selectors too.
const STALE_RE = new RegExp(
  ["StalePrice", toFunctionSelector("StalePrice()"), toFunctionSelector("StalePrice(address)")].join("|"),
  "i",
);

// Revert names (custom errors) that investors may hit, in plain words.
const KNOWN_REVERTS: [RegExp, string][] = [
  [STALE_RE, STALE_PRICE_MESSAGE],
  [/TvlCap|CapExceeded/i, "This deposit would exceed the fund's TVL cap. Try a smaller amount."],
  [/Paused|EnforcedPause/i, "The fund is paused. Deposits and redemptions are on hold; emergency exit still works."],
  [new RegExp(`NotInvestor|${toFunctionSelector("NotInvestor()")}`, "i"), "This fund is invite-only. Send your wallet address to the manager."],
  [/NothingPending/, "Nothing is waiting to settle."],
  [/BelowMinimum/, "That amount is below the fund's minimum deposit."],
  [/ZeroAmount/, "Enter an amount above zero."],
  [/WRONG_NONCE/, "Your wallet's transaction count is out of sync with Hedera. In MetaMask: Settings → Advanced → Clear activity tab data, then try again."],
  [/insufficient (allowance|balance)|ERC20Insufficient|InsufficientBalance/i, "Not enough balance or allowance for this amount."],
  [/TooSoon|AlreadyDripped|Cooldown|DripLocked/i, "You already claimed today. Come back when the countdown ends."],
];

function errorText(error: unknown): string {
  const parts: string[] = [];
  let cur: unknown = error;
  for (let depth = 0; cur && depth < 6; depth++) {
    const e = cur as { shortMessage?: string; message?: string; details?: string; data?: unknown; errorName?: string; cause?: unknown };
    parts.push(e.errorName ?? "", e.shortMessage ?? "", e.message ?? "", e.details ?? "", typeof e.data === "string" ? e.data : "");
    cur = e.cause;
  }
  return parts.join(" | ");
}

export function isStalePriceError(error: unknown): boolean {
  return STALE_RE.test(errorText(error));
}

export function humanizeError(error: unknown): string {
  const text = errorText(error);
  if (/user rejected|denied transaction|rejected the request/i.test(text)) return "You rejected the request in MetaMask.";
  const known = KNOWN_REVERTS.find(([re]) => re.test(text));
  if (known) return known[1];
  const first = (error as { shortMessage?: string })?.shortMessage ?? (error as Error)?.message ?? "Transaction failed.";
  return first.split("\n")[0].slice(0, 180);
}
