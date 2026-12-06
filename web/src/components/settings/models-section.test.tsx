import { screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { db } from "@/mocks/handlers";
import { server } from "@/mocks/server";
import { renderWithClient } from "@/test/render";
import { ModelsSection } from "./models-section";

const bodiesOf = (path: string) => {
  const bodies: Record<string, unknown>[] = [];
  server.events.on("request:start", async ({ request }) => {
    if (request.method === "POST" && new URL(request.url).pathname === `/api/orchestrator${path}`) bodies.push(await request.clone().json());
  });
  return bodies;
};

describe("ModelsSection", () => {
  it("replaces a saved key, picks a listed model and binds the roles", async () => {
    const created = bodiesOf("/llm/connections");
    const listed = bodiesOf("/llm/models");
    const { user } = renderWithClient(<ModelsSection />);
    await user.click(await screen.findByRole("button", { name: "Add a connection" }));
    expect(screen.getByLabelText("Base URL")).toHaveValue("https://api.groq.com/openai/v1");
    await user.click(await screen.findByRole("button", { name: "Replace key" }));
    await user.type(screen.getByLabelText("API key"), "gsk_test");
    await vi.waitFor(() => expect(listed.at(-1)).toEqual({ type: "openai", base_url: "https://api.groq.com/openai/v1", api_key: "gsk_test" }));
    await user.click(await screen.findByRole("combobox", { name: "Model" }));
    await user.click(await screen.findByRole("option", { name: "llama-3.3-70b-versatile" }));
    await user.click(screen.getByRole("button", { name: "Connect" }));
    await vi.waitFor(() =>
      expect(created).toEqual([
        {
          name: "Groq",
          type: "openai",
          base_url: "https://api.groq.com/openai/v1",
          api_key: "gsk_test",
          extra_params: { reasoning_format: "hidden" },
          max_concurrency: 3,
        },
      ]),
    );
    await user.click(await screen.findByRole("button", { name: "Test tool calls and JSON" }));
    await user.click(await screen.findByRole("button", { name: "Use these models" }));
    await vi.waitFor(() => expect(db.roles.find((r) => r.role === "default")?.model).toBe("llama-3.3-70b-versatile"));
    expect(db.roles.find((r) => r.role === "quick")?.model).toBe("llama-3.3-70b-versatile");
  });

  it("hides the key input when a key is saved and reuses that connection", async () => {
    const listed = bodiesOf("/llm/models");
    const { user } = renderWithClient(<ModelsSection />);
    await user.click(await screen.findByRole("button", { name: "Add a connection" }));
    expect(screen.getByText("•••• saved")).toBeInTheDocument();
    expect(screen.queryByLabelText("API key")).not.toBeInTheDocument();
    await user.click(await screen.findByRole("combobox", { name: "Model" }));
    await user.click(await screen.findByRole("option", { name: "openai/gpt-oss-120b" }));
    expect(listed[0]).toEqual({ connection_id: 1 });
    await user.click(screen.getByRole("button", { name: "Use saved connection" }));
    expect(await screen.findByRole("combobox", { name: "Deep model" })).toHaveTextContent("openai/gpt-oss-120b");
    expect(db.llm).toHaveLength(2);
  });

  it("falls back to a typed model id when listing fails", async () => {
    server.use(http.post("*/api/orchestrator/llm/models", () => HttpResponse.json({ error: { code: "invalid_api_key", message: "the provider rejected that API key" } }, { status: 422 })));
    const { user } = renderWithClient(<ModelsSection />);
    await user.click(await screen.findByRole("button", { name: "Add a connection" }));
    await user.click(await screen.findByRole("button", { name: "Replace key" }));
    await user.type(screen.getByLabelText("API key"), "bad");
    expect(await screen.findByText(/provider rejected that API key/)).toBeInTheDocument();
    await user.clear(screen.getByRole("textbox", { name: "Model" }));
    await user.type(screen.getByRole("textbox", { name: "Model" }), "my-model");
    expect(screen.getByRole("textbox", { name: "Model" })).toHaveValue("my-model");
  });

  it("picks role models from the provider list", async () => {
    const { user } = renderWithClient(<ModelsSection />);
    await user.click(await screen.findByRole("button", { name: "Test Groq" }));
    await user.click(await screen.findByRole("combobox", { name: "Quick model" }));
    await user.click(await screen.findByRole("option", { name: "llama-3.3-70b-versatile" }));
    await user.click(screen.getByRole("button", { name: "Test tool calls and JSON" }));
    await user.click(await screen.findByRole("button", { name: "Use these models" }));
    await vi.waitFor(() => expect(db.roles.find((r) => r.role === "quick")?.model).toBe("llama-3.3-70b-versatile"));
    expect(db.roles.find((r) => r.role === "default")?.model).toBe("qwen/qwen3.8-27b");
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
