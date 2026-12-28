export type AnalyticsSource = "REAL" | "SIMULATED";

export type WindowType =
  | "all"
  | "tumbling_10m"
  | "sliding_10m_5m"
  | "session_5m";

export type OperationStatus = "ALL" | "SUCCESS" | "FAILURE" | "DENIED";

export type GraphVertexType = "USER" | "ROLE" | "RESOURCE";

export type GraphRelationshipType = "HAS_ROLE" | "CAN_ACCESS" | "ACCESSED";

export interface ActivityFilter {
  windowType: WindowType;
  status: OperationStatus;
  from?: string;
  to?: string;
}

export interface GraphFilter {
  from?: string;
  to?: string;
  resourceType?: string;
  action?: string;
  relationship?: GraphRelationshipType | "";
  vertexType?: GraphVertexType | "";
}

export interface FreshnessMetadata {
  latestGeneratedAt: string | null;
  latestExportedAt: string | null;
  ageSeconds: number;
  isStale: boolean;
  staleThresholdSeconds: number;
  snapshotCount: number;
}

export interface SupportedFilters {
  dateRange: boolean;
  source: boolean;
  windowType: boolean;
  operationStatus: boolean;
  resourceType: boolean;
  action: boolean;
  notes?: string;
}

export interface ActivitySummary {
  totalEvents: number;
  successCount: number;
  failureCount: number;
  deniedCount: number;
  filteredEvents: number;
  successRatePct: number;
  errorRatePct: number;
  avgDurationMs: number;
  maxThroughputPerSec: number;
  peakActiveUsers: number;
  windowCount: number;
}

export interface TimeSeriesPoint {
  windowType: string;
  windowStart: string;
  windowEnd: string;
  eventCount: number;
  successCount: number;
  failureCount: number;
  deniedCount: number;
  filteredCount: number;
  successRatePct: number;
  errorRatePct: number;
  avgDurationMs: number;
  throughputEventsPerSec: number;
  activeUsers: number;
  generatedAt: string;
}

export interface ActivityAnalyticsResponse {
  tenantId: string;
  source: AnalyticsSource;
  appliedFilter: ActivityFilter;
  supportedFilters: SupportedFilters;
  freshness: FreshnessMetadata;
  summary: ActivitySummary;
  seriesByWindow: Record<string, TimeSeriesPoint[]>;
  timeSeries: TimeSeriesPoint[];
}

export interface GraphNode {
  id: string;
  vertexType: string;
  entityId: string;
  resourceType?: string | null;
  label: string;
  inDegree: number;
  outDegree: number;
  degree: number;
  accessedDistinctUsers: number;
  assignedRoleCount: number;
  componentId?: string | null;
  pageRankScore: number;
}

export interface GraphEdge {
  src: string;
  dst: string;
  relationship: string;
  isAuthorizedEdge: boolean;
  eventCount: number;
  actions: string[];
}

export interface GraphAnomaly {
  engine: string;
  signalId: string;
  signalType: string;
  classification: string;
  severity: string;
  vertexId: string;
  entityId: string;
  metricValue: number;
  details: string;
}

export interface GraphSummary {
  snapshotId: string;
  totalVertices: number;
  totalEdges: number;
  vertexCounts: Record<string, number>;
  avgDegree: number;
  maxDegree: number;
  totalMotifs: number;
  authorizedMotifs: number;
  unauthorizedMotifs: number;
  connectedComponentCount: number;
  maxComponentSize: number;
  degreeParityMismatches: number;
  partitionStrategy?: string;
  anomalyCount: number;
  truncated: boolean;
}

export interface GraphAnalyticsResponse {
  tenantId: string;
  source: AnalyticsSource;
  appliedFilter: GraphFilter;
  supportedFilters: SupportedFilters;
  freshness: FreshnessMetadata;
  summary: GraphSummary;
  availableResourceTypes: string[];
  availableActions: string[];
  nodes: GraphNode[];
  edges: GraphEdge[];
  topPageRank: GraphNode[];
  anomalies: GraphAnomaly[];
}

export interface DemoTenantSummary {
  tenantId: string;
  metricKeys: string[];
  latestGeneratedAt: string;
  snapshotCount: number;
}

export interface DemoTenantsResponse {
  tenants: DemoTenantSummary[];
}
