// A2A round-trip, no chain: A receives, calls B, returns B's answer. bun agents/roundtrip.ts
import { a2a, serve } from "./lib.ts";

const b = serve(9201, "echo-b", "test agent B", ["echo"], async (d) => ({ from: "b", echo: d.text }));
const a = serve(9202, "relay-a", "test agent A", ["relay"], async (d) => ({ from: "a", viaB: await a2a(b.cardUrl, { text: d.text }) }));

const out = await a2a(a.cardUrl, { text: "hello" });
const card = await (await fetch(b.cardUrl)).json();
a.server.stop();
b.server.stop();
if (JSON.stringify(out) !== JSON.stringify({ from: "a", viaB: { from: "b", echo: "hello" } }) || card.name !== "echo-b") throw new Error(`bad round-trip ${JSON.stringify(out)}`);
console.log("a2a round-trip ok", JSON.stringify(out));
