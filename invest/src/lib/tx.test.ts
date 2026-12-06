import { describe, expect, it } from "vitest";
import { toFunctionSelector } from "viem";
import { humanizeError, idleTx, isBusy, isStalePriceError, STALE_PRICE_MESSAGE, txReducer, type TxEvent, type TxState } from "./tx";

const run = (events: TxEvent[], from: TxState = idleTx) => events.reduce(txReducer, from);

describe("txReducer", () => {
  it("walks approve then deposit to success", () => {
    const s = run([
      { type: "sign", step: 1, total: 2, label: "Approve hUSDC" },
      { type: "submitted", hash: "0xa" },
      { type: "confirmed" },
      { type: "sign", step: 2, total: 2, label: "Request deposit" },
      { type: "submitted", hash: "0xb" },
      { type: "confirmed" },
    ]);
    expect(s).toEqual({ status: "success", hash: "0xb" });
  });

  it("stays confirming after a non-final step confirms", () => {
    const s = run([{ type: "sign", step: 1, total: 2, label: "Approve" }, { type: "submitted", hash: "0xa" }, { type: "confirmed" }]);
    expect(s.status).toBe("confirming");
    expect(isBusy(s)).toBe(true);
  });

  it("keeps the hash on a failed confirmation", () => {
    const s = run([{ type: "sign", step: 1, total: 1, label: "Settle" }, { type: "submitted", hash: "0xa" }, { type: "fail", error: new Error("reverted") }]);
    expect(s).toMatchObject({ status: "error", hash: "0xa" });
  });

  it("ignores out-of-order events", () => {
    expect(run([{ type: "submitted", hash: "0xa" }])).toEqual(idleTx);
    expect(run([{ type: "confirmed" }])).toEqual(idleTx);
    expect(run([{ type: "fail", error: "x" }])).toEqual(idleTx);
  });

  it("resets", () => {
    expect(run([{ type: "sign", step: 1, total: 1, label: "x" }, { type: "reset" }])).toEqual(idleTx);
  });
});

describe("humanizeError", () => {
  it("explains a MetaMask rejection", () => {
    expect(humanizeError({ shortMessage: "User rejected the request." })).toBe("You rejected the request in MetaMask.");
  });

  it("maps StalePrice by name or raw selector, through the cause chain", () => {
    expect(humanizeError({ message: "outer", cause: { errorName: "StalePrice" } })).toBe(STALE_PRICE_MESSAGE);
    const data = `${toFunctionSelector("StalePrice(address)")}000000000000000000000000abc`;
    expect(isStalePriceError({ message: "execution reverted", cause: { data } })).toBe(true);
    expect(isStalePriceError(new Error("out of gas"))).toBe(false);
  });

  it("maps NotInvestor by name or raw selector", () => {
    const invite = "This fund is invite-only. Send your wallet address to the manager.";
    expect(humanizeError({ cause: { errorName: "NotInvestor" } })).toBe(invite);
    expect(humanizeError({ message: "execution reverted", cause: { data: toFunctionSelector("NotInvestor()") } })).toBe(invite);
  });

  it("falls back to the first line of the message", () => {
    expect(humanizeError(new Error("boom\nstack"))).toBe("boom");
  });
});
