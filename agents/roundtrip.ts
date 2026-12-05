// A2A round-trip check: agent A receives a message, calls agent B over A2A, returns B's answer.
// bun agents/roundtrip.ts
import assert from "node:assert";
import { a2a, serve } from "./lib.ts";

const b = serve(9201, "echo-b", "test agent B", ["echo"], async (d) => ({ from: "b", echo: d.text }));
const a = serve(9202, "relay-a", "test agent A", ["relay"], async (d) => ({ from: "a", viaB: await a2a(b.cardUrl, { text: d.text }) }));

const out = await a2a(a.cardUrl, { text: "hello" });
assert.deepStrictEqual(out, { from: "a", viaB: { from: "b", echo: "hello" } });
const card = await (await fetch(b.cardUrl)).json();
assert.equal(card.name, "echo-b");
console.log("a2a round-trip ok", JSON.stringify(out));
a.server.close();
b.server.close();
