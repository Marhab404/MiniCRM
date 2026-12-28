"use client";

import { ApiError } from "@/core/errors";
import { EmptyState, ErrorState, LoadingState } from "@/core/ui";
import {
  type ActivityAnalyticsResponse,
  type ActivityFilter,
  ActivityOverview,
  AnalyticsFilters,
  type AnalyticsSource,
  AnomalySignalsTable,
  type DemoTenantSummary,
  FreshnessBanner,
  type FreshnessMetadata,
  type GraphAnalyticsResponse,
  type GraphFilter,
  GraphMetricsCharts,
  InteractiveGraphExplorer,
  WindowTimeSeriesChart,
} from "@/modules/analytics";
import { Alert, Button } from "@heroui/react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import {
  fetchDemoActivityAnalytics,
  fetchDemoGraphAnalytics,
  fetchDemoTenants,
  fetchWorkspaceActivityAnalytics,
  fetchWorkspaceGraphAnalytics,
} from "./queries";

export interface AnalyticsDashboardProps {
  activeWorkspace: {
    id: string;
    name: string;
    role: string;
  } | null;
}

const DEFAULT_ACTIVITY_FILTER: ActivityFilter = {
  windowType: "all",
  status: "ALL",
};

const DEFAULT_GRAPH_FILTER: GraphFilter = {
  resourceType: "",
  action: "",
  relationship: "",
  vertexType: "",
};

const AUTO_REFRESH_SECONDS = 30;

function mergeFreshness(
  activity: ActivityAnalyticsResponse | null,
  graph: GraphAnalyticsResponse | null,
): FreshnessMetadata | null {
  const a = activity?.freshness ?? null;
  const g = graph?.freshness ?? null;
  if (!a) return g;
  if (!g) return a;

  const latest =
    a.latestGeneratedAt && g.latestGeneratedAt
      ? a.latestGeneratedAt > g.latestGeneratedAt
        ? a
        : g
      : a.latestGeneratedAt
        ? a
        : g;

  return {
    latestGeneratedAt: latest.latestGeneratedAt,
    latestExportedAt: latest.latestExportedAt,
    ageSeconds: Math.min(a.ageSeconds, g.ageSeconds),
    isStale: a.isStale && g.isStale,
    staleThresholdSeconds: Math.max(
      a.staleThresholdSeconds,
      g.staleThresholdSeconds,
    ),
    snapshotCount: a.snapshotCount + g.snapshotCount,
  };
}

export function AnalyticsDashboard({
  activeWorkspace,
}: AnalyticsDashboardProps) {
  const [sourceMode, setSourceMode] = useState<AnalyticsSource>("REAL");
  const [demoTenants, setDemoTenants] = useState<DemoTenantSummary[]>([]);
  const [selectedDemoTenantId, setSelectedDemoTenantId] = useState("");
  const [activityFilter, setActivityFilter] = useState<ActivityFilter>(
    DEFAULT_ACTIVITY_FILTER,
  );
  const [graphFilter, setGraphFilter] =
    useState<GraphFilter>(DEFAULT_GRAPH_FILTER);

  const [activityData, setActivityData] =
    useState<ActivityAnalyticsResponse | null>(null);
  const [graphData, setGraphData] = useState<GraphAnalyticsResponse | null>(
    null,
  );
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [autoRefreshEnabled, setAutoRefreshEnabled] = useState(true);

  const canViewAnalytics =
    activeWorkspace?.role === "ADMIN" || activeWorkspace?.role === "MANAGER";
  const workspaceId = activeWorkspace?.id ?? null;

  useEffect(() => {
    if (!workspaceId || !canViewAnalytics) {
      setDemoTenants([]);
      setSelectedDemoTenantId("");
      return;
    }

    const controller = new AbortController();
    void fetchDemoTenants(controller.signal)
      .then((res) => {
        if (controller.signal.aborted) {
          return;
        }
        setDemoTenants(res.tenants);
        setSelectedDemoTenantId((prev) =>
          prev && res.tenants.some((t) => t.tenantId === prev)
            ? prev
            : (res.tenants[0]?.tenantId ?? ""),
        );
      })
      .catch((err) => {
        if (err instanceof Error && err.name === "AbortError") {
          return;
        }
        setDemoTenants([]);
      });

    return () => controller.abort();
  }, [workspaceId, canViewAnalytics]);

  const loadAnalytics = useCallback(
    async (signal?: AbortSignal) => {
      if (!workspaceId || !canViewAnalytics) {
        setActivityData(null);
        setGraphData(null);
        setError(null);
        setIsLoading(false);
        return;
      }

      if (sourceMode === "SIMULATED" && !selectedDemoTenantId) {
        setActivityData(null);
        setGraphData(null);
        setIsLoading(false);
        return;
      }

      setIsLoading(true);
      setError(null);
      try {
        const [nextActivity, nextGraph] =
          sourceMode === "REAL"
            ? await Promise.all([
                fetchWorkspaceActivityAnalytics(activityFilter, signal),
                fetchWorkspaceGraphAnalytics(graphFilter, signal),
              ])
            : await Promise.all([
                fetchDemoActivityAnalytics(
                  selectedDemoTenantId,
                  activityFilter,
                  signal,
                ),
                fetchDemoGraphAnalytics(
                  selectedDemoTenantId,
                  graphFilter,
                  signal,
                ),
              ]);

        if (!signal?.aborted) {
          setActivityData(nextActivity);
          setGraphData(nextGraph);
        }
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") {
          return;
        }
        setError(
          err instanceof ApiError
            ? err.message
            : "Unable to load analytics snapshots.",
        );
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [
      workspaceId,
      canViewAnalytics,
      sourceMode,
      selectedDemoTenantId,
      activityFilter,
      graphFilter,
    ],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadAnalytics(controller.signal);
    return () => controller.abort();
  }, [loadAnalytics]);

  useEffect(() => {
    if (!autoRefreshEnabled || !workspaceId || !canViewAnalytics) {
      return;
    }
    const timer = setInterval(() => {
      void loadAnalytics();
    }, AUTO_REFRESH_SECONDS * 1000);
    return () => clearInterval(timer);
  }, [autoRefreshEnabled, workspaceId, canViewAnalytics, loadAnalytics]);

  if (!activeWorkspace) {
    return (
      <EmptyState
        title="No active workspace selected"
        description="Select or create a workspace to inspect activity and graph analytics."
        action={
          <Link href="/workspaces">
            <Button size="sm">Choose workspace</Button>
          </Link>
        }
      />
    );
  }

  if (!canViewAnalytics) {
    return (
      <Alert status="warning">
        <Alert.Indicator />
        <Alert.Content>
          <Alert.Title>Restricted access</Alert.Title>
          <Alert.Description>
            Analytics dashboards are restricted to workspace admins and
            managers.
          </Alert.Description>
        </Alert.Content>
      </Alert>
    );
  }

  const freshness = mergeFreshness(activityData, graphData);
  const displayedTenantId =
    sourceMode === "REAL" ? activeWorkspace.id : selectedDemoTenantId || "none";
  const hasAnySnapshots =
    (activityData?.freshness.snapshotCount ?? 0) > 0 ||
    (graphData?.freshness.snapshotCount ?? 0) > 0;

  return (
    <div className="space-y-6">
      <FreshnessBanner
        source={sourceMode}
        tenantId={displayedTenantId}
        freshness={freshness}
        autoRefreshEnabled={autoRefreshEnabled}
        refreshIntervalSeconds={AUTO_REFRESH_SECONDS}
        isRefreshing={isLoading}
        onToggleAutoRefresh={() => setAutoRefreshEnabled((prev) => !prev)}
        onRefreshNow={() => {
          void loadAnalytics();
        }}
      />

      <AnalyticsFilters
        sourceMode={sourceMode}
        canAccessRealWorkspace={canViewAnalytics}
        demoTenants={demoTenants}
        selectedDemoTenantId={selectedDemoTenantId}
        activityFilter={activityFilter}
        graphFilter={graphFilter}
        availableResourceTypes={graphData?.availableResourceTypes ?? []}
        availableActions={graphData?.availableActions ?? []}
        isLoading={isLoading}
        onSourceModeChange={(nextMode) => {
          setSourceMode(nextMode);
        }}
        onDemoTenantChange={(nextTenantId) => {
          setSelectedDemoTenantId(nextTenantId);
        }}
        onApplyFilters={({
          activityFilter: nextAct,
          graphFilter: nextGraph,
        }) => {
          setActivityFilter(nextAct);
          setGraphFilter(nextGraph);
        }}
      />

      {error ? (
        <ErrorState
          title="Unable to load analytics"
          message={error}
          onRetry={() => {
            void loadAnalytics();
          }}
        />
      ) : null}

      {isLoading && !activityData && !graphData ? (
        <LoadingState label="Loading PostgreSQL analytics snapshots..." />
      ) : null}

      {sourceMode === "SIMULATED" && !isLoading && demoTenants.length === 0 ? (
        <EmptyState
          title="No synthetic demo datasets available"
          description="Run the Big Data analytics exporter against synthetic Spark outputs to populate SIMULATED demo snapshots."
        />
      ) : null}

      {!isLoading && !error && activityData && graphData && !hasAnySnapshots ? (
        <EmptyState
          title="No analytics snapshots exported yet"
          description={`No PostgreSQL snapshots were found for ${sourceMode === "REAL" ? "this workspace" : "the selected demo tenant"}. Run the Big Data exporter pipeline to materialize Gold, GraphFrames, and GraphX metrics.`}
        />
      ) : null}

      {activityData ? (
        <div className="space-y-6">
          <ActivityOverview
            summary={activityData.summary}
            statusFilter={activityFilter.status}
          />
          <WindowTimeSeriesChart
            seriesByWindow={activityData.seriesByWindow}
            fallbackSeries={activityData.timeSeries}
            activeWindowFilter={activityFilter.windowType}
          />
        </div>
      ) : null}

      {graphData ? (
        <div className="space-y-6">
          <InteractiveGraphExplorer
            nodes={graphData.nodes}
            edges={graphData.edges}
            summary={graphData.summary}
          />
          <GraphMetricsCharts
            summary={graphData.summary}
            nodes={graphData.nodes}
            topPageRank={graphData.topPageRank}
          />
          <AnomalySignalsTable anomalies={graphData.anomalies} />
        </div>
      ) : null}
    </div>
  );
}
