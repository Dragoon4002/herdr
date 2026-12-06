import { describe, expect, it } from "vitest";
import { createSSEParser, readSSE, type SSEMessage } from "./sse";

function collect() {
  const out: SSEMessage[] = [];
  return { out, push: createSSEParser((m) => out.push(m)) };
}

describe("createSSEParser", () => {
  it("parses events split across chunks", () => {
    const { out, push } = collect();
    push('event: tok');
    push('en\ndata: {"text":"Hi"}\n');
    push("\nevent: done\ndata: {}\n\n");
    expect(out).toEqual([
      { event: "token", data: '{"text":"Hi"}' },
      { event: "done", data: "{}" },
    ]);
  });

  it("joins multi-line data, ignores comments, defaults to message", () => {
    const { out, push } = collect();
    push(": keepalive\n\ndata: a\ndata: b\n\n");
    expect(out).toEqual([{ event: "message", data: "a\nb" }]);
  });

  it("handles CRLF line endings", () => {
    const { out, push } = collect();
    push("event: tick\r\ndata: 1\r\n\r\n");
    expect(out).toEqual([{ event: "tick", data: "1" }]);
  });
});

describe("readSSE", () => {
  it("reads a streamed response body", async () => {
    const body = new ReadableStream({
      start(c) {
        c.enqueue(new TextEncoder().encode("event: a\ndata: 1\n\nevent: b\n"));
        c.enqueue(new TextEncoder().encode("data: 2\n\n"));
        c.close();
      },
    });
    const out: SSEMessage[] = [];
    await readSSE(new Response(body), (m) => out.push(m));
    expect(out.map((m) => m.event)).toEqual(["a", "b"]);
  });
});
