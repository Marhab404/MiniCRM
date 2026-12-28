import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { AnalyticsDashboard } from "../index";

beforeAll(() => {
  if (typeof globalThis.ResizeObserver === "undefined") {
    globalThis.ResizeObserver = class ResizeObserver {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
  }
});

function buildActivityPayload(source: "REAL" | "SIMULATED", tenantId: string) {
  return {
    tenantId,
    source,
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
      latestGeneratedAt: new Date().toISOString(),
      latestExportedAt: new Date().toISOString(),
      ageSeconds: 12,
      isStale: false,
      staleThresholdSeconds: 300,
      snapshotCount: 3,
    },
    summary: {
      totalEvents: source === "REAL" ? 25 : 120,
      successCount: source === "REAL" ? 24 : 110,
      failureCount: 1,
      deniedCount: source === "REAL" ? 0 : 9,
      filteredEvents: source === "REAL" ? 25 : 120,
      successRatePct: source === "REAL" ? 96 : 91.7,
      errorRatePct: source === "REAL" ? 4 : 8.3,
      avgDurationMs: 11.4,
      maxThroughputPerSec: 2.5,
      peakActiveUsers: source === "REAL" ? 3 : 12,
      windowCount: 1,
    },
    seriesByWindow: {
      tumbling_10m: [],
      sliding_10m_5m: [],
      session_5m: [],
    },
    timeSeries: [],
  };
}

function buildGraphPayload(source: "REAL" | "SIMULATED", tenantId: string) {
  return {
    tenantId,
    source,
    appliedFilter: {},
    supportedFilters: {
      dateRange: true,
      source: true,
      windowType: false,
      operationStatus: false,
      resourceType: true,
      action: true,
    },
    freshness: {
      latestGeneratedAt: new Date().toISOString(),
      latestExportedAt: new Date().toISOString(),
      ageSeconds: 12,
      isStale: false,
      staleThresholdSeconds: 300,
      snapshotCount: 2,
    },
    summary: {
      snapshotId: "snap-latest",
      totalVertices: 1,
      totalEdges: 0,
      vertexCounts: { USER: 1 },
      avgDegree: 0,
      maxDegree: 0,
      totalMotifs: 0,
      authorizedMotifs: 0,
      unauthorizedMotifs: 0,
      connectedComponentCount: 1,
      maxComponentSize: 1,
      degreeParityMismatches: 0,
      partitionStrategy: "EdgePartition2D",
      anomalyCount: 0,
      truncated: false,
    },
    availableResourceTypes: ["company"],
    availableActions: ["company.create"],
    nodes: [
      {
        id: `${tenantId}:USER:u1`,
        vertexType: "USER",
        entityId: "u1",
        label: source === "REAL" ? "Real Admin" : "Demo Actor",
        inDegree: 0,
        outDegree: 0,
        degree: 0,
        accessedDistinctUsers: 0,
        assignedRoleCount: 1,
        componentId: "comp-0",
        pageRankScore: 0.5,
      },
    ],
    edges: [],
    topPageRank: [],
    anomalies: [],
  };
}

function pressButton(element: HTMLElement) {
  fireEvent.pointerDown(element, { pointerType: "mouse", button: 0 });
  fireEvent.mouseDown(element, { button: 0 });
  fireEvent.pointerUp(element, { pointerType: "mouse", button: 0 });
  fireEvent.mouseUp(element, { button: 0 });
  fireEvent.click(element);
}

describe("analytics plug", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("denies analytics dashboard for MEMBER role without fetching", () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    render(
      <AnalyticsDashboard
        activeWorkspace={{ id: "ws-1", name: "Acme", role: "MEMBER" }}
      />,
    );

    expect(screen.getByText("Restricted access")).toBeInTheDocument();
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it("loads REAL workspace analytics and switches cleanly to isolated SIMULATED demo data", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
      const url = typeof input === "string" ? input : input.toString();
      if (url.includes("/api/v1/analytics/demo/tenants")) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              tenants: [
                {
                  tenantId: "demo-tenant-001",
                  metricKeys: ["gold.kpi_tumbling_10m"],
                  latestGeneratedAt: new Date().toISOString(),
                  snapshotCount: 6,
                },
              ],
            }),
            { status: 200 },
          ),
        );
      }
      if (url.includes("/api/v1/workspaces/current/analytics/activity")) {
        return Promise.resolve(
          new Response(JSON.stringify(buildActivityPayload("REAL", "ws-1")), {
            status: 200,
          }),
        );
      }
      if (url.includes("/api/v1/workspaces/current/analytics/graph")) {
        return Promise.resolve(
          new Response(JSON.stringify(buildGraphPayload("REAL", "ws-1")), {
            status: 200,
          }),
        );
      }
      if (url.includes("/api/v1/analytics/demo/activity")) {
        return Promise.resolve(
          new Response(
            JSON.stringify(
              buildActivityPayload("SIMULATED", "demo-tenant-001"),
            ),
            { status: 200 },
          ),
        );
      }
      if (url.includes("/api/v1/analytics/demo/graph")) {
        return Promise.resolve(
          new Response(
            JSON.stringify(buildGraphPayload("SIMULATED", "demo-tenant-001")),
            { status: 200 },
          ),
        );
      }
      return Promise.resolve(new Response("Not found", { status: 404 }));
    });

    render(
      <AnalyticsDashboard
        activeWorkspace={{ id: "ws-1", name: "Acme", role: "ADMIN" }}
      />,
    );

    await waitFor(() => {
      expect(screen.getByText("REAL Workspace Snapshots")).toBeInTheDocument();
      expect(screen.getByText("25")).toBeInTheDocument();
      expect(screen.getAllByText("Real Admin").length).toBeGreaterThan(0);
    });

    const demoButton = screen.getByRole("button", {
      name: "Academic Demo (SIMULATED)",
    });
    await waitFor(() => {
      expect(demoButton).toBeEnabled();
    });
    pressButton(demoButton);

    await waitFor(() => {
      expect(screen.getByText("SIMULATED Academic Demo")).toBeInTheDocument();
      expect(screen.getByText("120")).toBeInTheDocument();
      expect(screen.getAllByText("Demo Actor").length).toBeGreaterThan(0);
    });
  });
});
