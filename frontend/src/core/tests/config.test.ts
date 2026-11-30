import { afterEach, describe, expect, it, vi } from "vitest";
import { loadPublicConfig } from "../config";

describe("loadPublicConfig", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("loads default values when env vars are unset", () => {
    vi.stubEnv("NEXT_PUBLIC_API_BASE_URL", "");
    vi.stubEnv("NEXT_PUBLIC_API_TIMEOUT_MS", "");

    const cfg = loadPublicConfig();
    expect(cfg.apiBaseUrl).toBe("http://localhost:8080");
    expect(cfg.apiTimeoutMs).toBe(5000);
  });

  it("rejects invalid NEXT_PUBLIC_API_BASE_URL", () => {
    vi.stubEnv("NEXT_PUBLIC_API_BASE_URL", "not-a-url");
    expect(() => loadPublicConfig()).toThrow();
  });
});
