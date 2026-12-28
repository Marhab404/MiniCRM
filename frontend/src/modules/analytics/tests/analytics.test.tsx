import { fireEvent, render, screen } from "@testing-library/react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import {
  ActivityOverview,
  AnomalySignalsTable,
  FreshnessBanner,
  GraphMetricsCharts,
  InteractiveGraphExplorer,
  WindowTimeSeriesChart,
} from "../index";
import type {
  GraphEdge,
  GraphNode,
  GraphSummary,
  TimeSeriesPoint,
} from "../types";

beforeAll(() => {
  if (typeof globalThis.ResizeObserver === "undefined") {
    globalThis.ResizeObserver = class ResizeObserver {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
  }
});

const SAMPLE_NODES: GraphNode[] = [
  {
    id: "t1:USER:u1",
    vertexType: "USER",
    entityId: "u1",
    label: "alice",
    inDegree: 0,
    outDegree: 2,
    degree: 2,
    accessedDistinctUsers: 0,
    assignedRoleCount: 1,
    componentId: "comp-1",
    pageRankScore: 0.21,
  },
  {
    id: "t1:ROLE:ADMIN",
    vertexType: "ROLE",
    entityId: "ADMIN",
    label: "ADMIN",
    inDegree: 1,
    outDegree: 1,
    degree: 2,
    accessedDistinctUsers: 0,
    assignedRoleCount: 0,
    componentId: "comp-1",
    pageRankScore: 0.44,
  },
  {
    id: "t1:RESOURCE:c1",
    vertexType: "RESOURCE",
    entityId: "c1",
    resourceType: "company",
    label: "company:c1",
    inDegree: 2,
    outDegree: 0,
    degree: 2,
    accessedDistinctUsers: 1,
    assignedRoleCount: 0,
    componentId: "comp-1",
    pageRankScore: 0.35,
  },
];

const SAMPLE_EDGES: GraphEdge[] = [
  {
    src: "t1:USER:u1",
    dst: "t1:ROLE:ADMIN",
    relationship: "HAS_ROLE",
    isAuthorizedEdge: true,
    eventCount: 1,
    actions: [],
  },
  {
    src: "t1:ROLE:ADMIN",
    dst: "t1:RESOURCE:c1",
    relationship: "CAN_ACCESS",
    isAuthorizedEdge: true,
    eventCount: 1,
    actions: [],
  },
  {
    src: "t1:USER:u1",
    dst: "t1:RESOURCE:c1",
    relationship: "ACCESSED",
    isAuthorizedEdge: false,
    eventCount: 3,
    actions: ["company.update"],
  },
];

const SAMPLE_SUMMARY: GraphSummary = {
  snapshotId: "snap-1",
  totalVertices: 3,
  totalEdges: 3,
  vertexCounts: { USER: 1, ROLE: 1, RESOURCE: 1 },
  avgDegree: 2,
  maxDegree: 2,
  totalMotifs: 1,
  authorizedMotifs: 0,
  unauthorizedMotifs: 1,
  connectedComponentCount: 1,
  maxComponentSize: 3,
  degreeParityMismatches: 0,
  partitionStrategy: "EdgePartition2D",
  anomalyCount: 1,
  truncated: false,
};

describe("analytics UI components", () => {
  it("renders stale warning and triggers refresh handlers on FreshnessBanner", () => {
    const onToggle = vi.fn();
    const onRefresh = vi.fn();
    render(
      <FreshnessBanner
        source="SIMULATED"
        tenantId="demo-tenant-001"
        freshness={{
          latestGeneratedAt: "2026-12-28T10:00:00Z",
          latestExportedAt: "2026-12-28T10:01:00Z",
          ageSeconds: 900,
          isStale: true,
          staleThresholdSeconds: 300,
          snapshotCount: 6,
        }}
        autoRefreshEnabled={true}
        refreshIntervalSeconds={30}
        isRefreshing={false}
        onToggleAutoRefresh={onToggle}
        onRefreshNow={onRefresh}
      />,
    );

    expect(screen.getByText("SIMULATED Academic Demo")).toBeInTheDocument();
    expect(
      screen.getByText("Analytics snapshots are stale"),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /Refresh now/i }));
    expect(onRefresh).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole("button", { name: /Auto-refresh/i }));
    expect(onToggle).toHaveBeenCalledTimes(1);
  });

  it("displays activity KPI cards and switches time-series windows", () => {
    const points: Record<string, TimeSeriesPoint[]> = {
      tumbling_10m: [
        {
          windowType: "tumbling_10m",
          windowStart: "2026-12-28T12:00:00Z",
          windowEnd: "2026-12-28T12:10:00Z",
          eventCount: 40,
          successCount: 36,
          failureCount: 2,
          deniedCount: 2,
          filteredCount: 40,
          successRatePct: 90,
          errorRatePct: 10,
          avgDurationMs: 14.2,
          throughputEventsPerSec: 0.067,
          activeUsers: 5,
          generatedAt: "2026-12-28T12:10:00Z",
        },
      ],
      sliding_10m_5m: [],
      session_5m: [],
    };

    render(
      <div>
        <ActivityOverview
          summary={{
            totalEvents: 40,
            successCount: 36,
            failureCount: 2,
            deniedCount: 2,
            filteredEvents: 40,
            successRatePct: 90,
            errorRatePct: 10,
            avgDurationMs: 14.2,
            maxThroughputPerSec: 1.25,
            peakActiveUsers: 5,
            windowCount: 1,
          }}
          statusFilter="ALL"
        />
        <WindowTimeSeriesChart
          seriesByWindow={points}
          fallbackSeries={points.tumbling_10m}
          activeWindowFilter="all"
        />
      </div>,
    );

    expect(screen.getByText("40")).toBeInTheDocument();
    expect(screen.getByText("90.0%")).toBeInTheDocument();
    expect(screen.getByText("14.2 ms")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("tab", { name: /Session 5m/i }));
    expect(
      screen.getByText(/No time-series buckets recorded for session_5m/i),
    ).toBeInTheDocument();
  });

  it("renders interactive graph explorer, allows selecting vertices, and shows anomalies", () => {
    render(
      <div>
        <InteractiveGraphExplorer
          nodes={SAMPLE_NODES}
          edges={SAMPLE_EDGES}
          summary={SAMPLE_SUMMARY}
        />
        <GraphMetricsCharts
          summary={SAMPLE_SUMMARY}
          nodes={SAMPLE_NODES}
          topPageRank={SAMPLE_NODES}
        />
        <AnomalySignalsTable
          anomalies={[
            {
              engine: "graphframes",
              signalId: "sig-1",
              signalType: "UNAUTHORIZED_ACCESS",
              classification: "REVIEW_SIGNAL",
              severity: "HIGH",
              vertexId: "t1:USER:u1",
              entityId: "u1",
              metricValue: 3,
              details: "Observed ACCESSED without CAN_ACCESS edge",
            },
          ]}
        />
      </div>,
    );

    fireEvent.click(
      screen.getByRole("button", { name: "Select vertex ROLE ADMIN" }),
    );
    expect(screen.getByText("0.4400")).toBeInTheDocument();
    expect(screen.getByText("UNAUTHORIZED_ACCESS")).toBeInTheDocument();
    expect(screen.getByText("REVIEW_SIGNAL")).toBeInTheDocument();
  });
});
