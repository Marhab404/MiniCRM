import { z } from "zod";

export const freshnessMetadataSchema = z.object({
  latestGeneratedAt: z.string().nullable(),
  latestExportedAt: z.string().nullable(),
  ageSeconds: z.number(),
  isStale: z.boolean(),
  staleThresholdSeconds: z.number(),
  snapshotCount: z.number(),
});

export const supportedFiltersSchema = z.object({
  dateRange: z.boolean(),
  source: z.boolean(),
  windowType: z.boolean(),
  operationStatus: z.boolean(),
  resourceType: z.boolean(),
  action: z.boolean(),
  notes: z.string().optional(),
});

export const timeSeriesPointSchema = z.object({
  windowType: z.string(),
  windowStart: z.string(),
  windowEnd: z.string(),
  eventCount: z.number(),
  successCount: z.number(),
  failureCount: z.number(),
  deniedCount: z.number(),
  filteredCount: z.number(),
  successRatePct: z.number(),
  errorRatePct: z.number(),
  avgDurationMs: z.number(),
  throughputEventsPerSec: z.number(),
  activeUsers: z.number(),
  generatedAt: z.string(),
});

export const activityAnalyticsResponseSchema = z.object({
  tenantId: z.string(),
  source: z.enum(["REAL", "SIMULATED"]),
  appliedFilter: z.object({
    windowType: z.enum(["all", "tumbling_10m", "sliding_10m_5m", "session_5m"]),
    status: z.enum(["ALL", "SUCCESS", "FAILURE", "DENIED"]),
    from: z.string().optional(),
    to: z.string().optional(),
  }),
  supportedFilters: supportedFiltersSchema,
  freshness: freshnessMetadataSchema,
  summary: z.object({
    totalEvents: z.number(),
    successCount: z.number(),
    failureCount: z.number(),
    deniedCount: z.number(),
    filteredEvents: z.number(),
    successRatePct: z.number(),
    errorRatePct: z.number(),
    avgDurationMs: z.number(),
    maxThroughputPerSec: z.number(),
    peakActiveUsers: z.number(),
    windowCount: z.number(),
  }),
  seriesByWindow: z.record(z.string(), z.array(timeSeriesPointSchema)),
  timeSeries: z.array(timeSeriesPointSchema),
});

export const graphNodeSchema = z.object({
  id: z.string(),
  vertexType: z.string(),
  entityId: z.string(),
  resourceType: z.string().nullable().optional(),
  label: z.string(),
  inDegree: z.number(),
  outDegree: z.number(),
  degree: z.number(),
  accessedDistinctUsers: z.number(),
  assignedRoleCount: z.number(),
  componentId: z.string().nullable().optional(),
  pageRankScore: z.number(),
});

export const graphEdgeSchema = z.object({
  src: z.string(),
  dst: z.string(),
  relationship: z.string(),
  isAuthorizedEdge: z.boolean(),
  eventCount: z.number(),
  actions: z.array(z.string()),
});

export const graphAnomalySchema = z.object({
  engine: z.string(),
  signalId: z.string(),
  signalType: z.string(),
  classification: z.string(),
  severity: z.string(),
  vertexId: z.string(),
  entityId: z.string(),
  metricValue: z.number(),
  details: z.string(),
});

export const graphAnalyticsResponseSchema = z.object({
  tenantId: z.string(),
  source: z.enum(["REAL", "SIMULATED"]),
  appliedFilter: z.object({
    from: z.string().optional(),
    to: z.string().optional(),
    resourceType: z.string().optional(),
    action: z.string().optional(),
    relationship: z.enum(["HAS_ROLE", "CAN_ACCESS", "ACCESSED", ""]).optional(),
    vertexType: z.enum(["USER", "ROLE", "RESOURCE", ""]).optional(),
  }),
  supportedFilters: supportedFiltersSchema,
  freshness: freshnessMetadataSchema,
  summary: z.object({
    snapshotId: z.string(),
    totalVertices: z.number(),
    totalEdges: z.number(),
    vertexCounts: z.record(z.string(), z.number()),
    avgDegree: z.number(),
    maxDegree: z.number(),
    totalMotifs: z.number(),
    authorizedMotifs: z.number(),
    unauthorizedMotifs: z.number(),
    connectedComponentCount: z.number(),
    maxComponentSize: z.number(),
    degreeParityMismatches: z.number(),
    partitionStrategy: z.string().optional(),
    anomalyCount: z.number(),
    truncated: z.boolean(),
  }),
  availableResourceTypes: z.array(z.string()),
  availableActions: z.array(z.string()),
  nodes: z.array(graphNodeSchema),
  edges: z.array(graphEdgeSchema),
  topPageRank: z.array(graphNodeSchema),
  anomalies: z.array(graphAnomalySchema),
});

export const demoTenantSummarySchema = z.object({
  tenantId: z.string(),
  metricKeys: z.array(z.string()),
  latestGeneratedAt: z.string(),
  snapshotCount: z.number(),
});

export const demoTenantsResponseSchema = z.object({
  tenants: z.array(demoTenantSummarySchema),
});
