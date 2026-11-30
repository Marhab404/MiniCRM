import { describe, expect, it } from "vitest";
import { healthReportSchema } from "../schema";

describe("healthReportSchema", () => {
  it("accepts a valid health report", () => {
    const parsed = healthReportSchema.parse({
      status: "ok",
      service: "minicrm-api",
      environment: "development",
      timestamp: "2026-11-30T00:00:00Z",
    });

    expect(parsed.status).toBe("ok");
  });

  it("rejects an invalid status", () => {
    expect(() =>
      healthReportSchema.parse({
        status: "down",
        service: "minicrm-api",
        environment: "development",
        timestamp: "2026-11-30T00:00:00Z",
      }),
    ).toThrow();
  });
});
