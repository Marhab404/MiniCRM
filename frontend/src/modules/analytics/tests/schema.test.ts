import { describe, expect, it } from "vitest";
import {
  activityAnalyticsResponseSchema,
  demoTenantsResponseSchema,
  graphAnalyticsResponseSchema,
} from "../schema";

describe("analytics Zod schemas", () => {
  it("parses valid activity analytics response", () => {
    const parsed = activityAnalyticsResponseSchema.parse({
      tenantId: "tenant-1",
      source: "REAL",
      appliedFilter: { windowType: "all", status: "ALL" },
      supportedFilters: {
        dateRange: true,
        source: true,
        windowType: true,
        operationStatus: true,
        resourceType: false,
        action: false,
      },
      freshness: {
        latestGeneratedAt: "2026-12-28T18:00:00Z",
        latestExportedAt: "2026-12-28T18:01:00Z",
        ageSeconds: 42,
        isStale: false,
        staleThresholdSeconds: 300,
        snapshotCount: 2,
      },
      summary: {
        totalEvents: 10,
        successCount: 8,
        failureCount: 1,
        deniedCount: 1,
        filteredEvents: 10,
        successRatePct: 80,
        errorRatePct: 20,
        avgDurationMs: 12.5,
        maxThroughputPerSec: 1.5,
        peakActiveUsers: 4,
        windowCount: 1,
      },
      seriesByWindow: {
        tumbling_10m: [],
        sliding_10m_5m: [],
        session_5m: [],
      },
      timeSeries: [],
    });

    expect(parsed.source).toBe("REAL");
    expect(parsed.summary.totalEvents).toBe(10);
  });

  it("rejects invalid source value in graph analytics response", () => {
    expect(() =>
      graphAnalyticsResponseSchema.parse({
        tenantId: "tenant-1",
        source: "UNKNOWN",
      }),
    ).toThrow();
  });

  it("parses demo tenants listing", () => {
    const res = demoTenantsResponseSchema.parse({
      tenants: [
        {
          tenantId: "demo-tenant-001",
          metricKeys: ["gold.kpi_tumbling_10m", "graph.topology"],
          latestGeneratedAt: "2026-12-28T18:00:00Z",
          snapshotCount: 12,
        },
      ],
    });
    expect(res.tenants).toHaveLength(1);
    expect(res.tenants[0]?.tenantId).toBe("demo-tenant-001");
  });
});
