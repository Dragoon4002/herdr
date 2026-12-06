import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { server } from "@/mocks/server";
import { api, ApiError } from "./client";

describe("api", () => {
  it("resolves 204 and empty bodies to undefined", async () => {
    server.use(
      http.post("*/api/orchestrator/no-content", () => new HttpResponse(null, { status: 204 })),
      http.get("*/api/orchestrator/empty", () => new HttpResponse("", { status: 200 })),
    );
    await expect(api("orchestrator", "/no-content", { body: {} })).resolves.toBeUndefined();
    await expect(api("orchestrator", "/empty")).resolves.toBeUndefined();
  });

  it("parses JSON and maps error envelopes", async () => {
    server.use(
      http.get("*/api/executor/ok", () => HttpResponse.json({ a: 1 })),
      http.get("*/api/executor/bad", () => HttpResponse.json({ error: { code: "nope", message: "No." } }, { status: 409 })),
    );
    await expect(api("executor", "/ok")).resolves.toEqual({ a: 1 });
    await expect(api("executor", "/bad")).rejects.toMatchObject(new ApiError(409, "nope", "No."));
  });
});
