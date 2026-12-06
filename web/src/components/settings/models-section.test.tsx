import { screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { db } from "@/mocks/handlers";
import { server } from "@/mocks/server";
import { renderWithClient } from "@/test/render";
import { ModelsSection } from "./models-section";

describe("ModelsSection", () => {
  it("adds a Groq Qwen connection, tests it and binds the roles", async () => {
    let created: Record<string, unknown> | undefined;
    server.events.on("request:start", async ({ request }) => {
      if (request.method === "POST" && new URL(request.url).pathname === "/api/orchestrator/llm/connections") created = await request.clone().json();
    });
    const { user } = renderWithClient(<ModelsSection />);
    await user.click(await screen.findByRole("button", { name: "Add a connection" }));
    expect(screen.getByLabelText("Base URL")).toHaveValue("https://api.groq.com/openai/v1");
    expect(screen.getByLabelText("Model")).toHaveValue("qwen/qwen3.8-27b");
    await user.type(screen.getByLabelText("API key"), "gsk_test");
    await user.click(screen.getByRole("button", { name: "Connect" }));
    await vi.waitFor(() =>
      expect(created).toEqual({
        name: "Groq",
        type: "openai",
        base_url: "https://api.groq.com/openai/v1",
        api_key: "gsk_test",
        extra_params: { reasoning_format: "hidden" },
        max_concurrency: 3,
      }),
    );
    await user.click(await screen.findByRole("button", { name: "Test tool calls and JSON" }));
    await user.click(await screen.findByRole("button", { name: "Use these models" }));
    await vi.waitFor(() => expect(db.roles.find((r) => r.role === "default")?.model).toBe("qwen/qwen3.8-27b"));
    expect(db.roles.find((r) => r.role === "quick")?.model).toBe("qwen/qwen3.8-27b");
  });

  it("shows the reason when the model fails the probe", async () => {
    server.use(http.post("*/api/orchestrator/llm/connections/:id/test", () => HttpResponse.json({ tools: false, json: false, latency_ms: 10, error: "401 invalid api key" })));
    const { user } = renderWithClient(<ModelsSection />);
    await user.click(await screen.findByRole("button", { name: "Test Groq" }));
    await user.click(await screen.findByRole("button", { name: "Test tool calls and JSON" }));
    expect(await screen.findByText(/401 invalid api key/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Use these models" })).toBeDisabled();
  });
});
