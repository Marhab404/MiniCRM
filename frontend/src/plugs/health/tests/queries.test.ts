import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchHealth } from "../queries";

describe("fetchHealth", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("fetches and validates health report from /api/v1/health", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          status: "ok",
          service: "minicrm-api",
          environment: "test",
          timestamp: "2026-11-30T12:00:00Z",
        }),
        { status: 200 },
      ),
    );

    const report = await fetchHealth();
    expect(report.service).toBe("minicrm-api");
    expect(report.status).toBe("ok");
  });
});
