import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterAll, afterEach, beforeAll } from "vitest";
import { MOCK_SESSION_KEY, resetMockDb } from "@/mocks/handlers";
import { server } from "@/mocks/server";

beforeAll(() => {
  server.listen({ onUnhandledFrame: "error" });
  localStorage.setItem(MOCK_SESSION_KEY, "1");
});
afterEach(() => {
  server.resetHandlers();
  resetMockDb();
  cleanup();
  localStorage.clear();
  localStorage.setItem(MOCK_SESSION_KEY, "1");
});
afterAll(() => server.close());

window.matchMedia ??= ((query: string) => ({
  matches: false,
  media: query,
  onchange: null,
  addListener: () => {},
  removeListener: () => {},
  addEventListener: () => {},
  removeEventListener: () => {},
  dispatchEvent: () => false,
})) as typeof window.matchMedia;

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

Element.prototype.scrollIntoView ??= function () {};
Element.prototype.hasPointerCapture ??= () => false;
