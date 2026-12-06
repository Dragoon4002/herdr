import { describe, expect, it } from "vitest";
import { ApiError } from "./api/client";
import { isSessionExpired, shouldSendToLogin } from "./session";

describe("isSessionExpired", () => {
  it("is true only for the unauthenticated code", () => {
    expect(isSessionExpired(new ApiError(401, "unauthenticated", "Sign in"))).toBe(true);
    expect(isSessionExpired(new ApiError(401, "bad_passphrase", "Wrong passphrase."))).toBe(false);
    expect(isSessionExpired(new ApiError(403, "unauthenticated", "x"))).toBe(false);
    expect(isSessionExpired(new Error("boom"))).toBe(false);
  });
});

describe("shouldSendToLogin", () => {
  it("never bounces the login or setup pages", () => {
    const expired = new ApiError(401, "unauthenticated", "Sign in");
    expect(shouldSendToLogin(expired, "/portfolio")).toBe(true);
    expect(shouldSendToLogin(expired, "/login")).toBe(false);
    expect(shouldSendToLogin(expired, "/setup")).toBe(false);
    expect(shouldSendToLogin(new ApiError(401, "bad_passphrase", "x"), "/portfolio")).toBe(false);
  });
});
