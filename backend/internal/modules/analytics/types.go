package analytics

import (
	"encoding/json"
	"time"
)

const (
	SourceReal      = "REAL"
	SourceSimulated = "SIMULATED"

	WindowAll          = "all"
	WindowTumbling10m  = "tumbling_10m"
	WindowSliding10m5m = "sliding_10m_5m"
	WindowSession5m    = "session_5m"

	StatusAll     = "ALL"
	StatusSuccess = "SUCCESS"
	StatusFailure = "FAILURE"
	StatusDenied  = "DENIED"

	DefaultStaleThresholdSeconds int64 = 300
)

// Metric key constants matching CRM-21 analytics_snapshots entries.
const (
	MetricGoldTumbling10m    = "gold.kpi_tumbling_10m"
	MetricGoldSliding10m5m   = "gold.kpi_sliding_10m_5m"
	MetricGoldSession5m      = "gold.kpi_session_5m"
	MetricGraphFramesSummary = "graphframes.summary"
	MetricGraphFramesAnomaly = "graphframes.anomalies"
	MetricGraphXSummary      = "graphx.summary"
	MetricGraphXAnomaly      = "graphx.anomalies"
	MetricGraphTopology      = "graph.topology"
)

// SnapshotRecord represents one persisted row from analytics_snapshots.
type SnapshotRecord struct {
	ID          string
	TenantID    string
	Source      string
	MetricKey   string
	WindowStart time.Time
	WindowEnd   time.Time
	MetricValue json.RawMessage
	GeneratedAt time.Time
	ExportedAt  time.Time
}

// ActivityFilter defines query filters for activity analytics.
type ActivityFilter struct {
	WindowType string `json:"windowType"`
	Status     string `json:"status"`
	From       string `json:"from,omitempty"`
	To         string `json:"to,omitempty"`
}

// GraphFilter defines query filters for graph analytics.
type GraphFilter struct {
	From         string `json:"from,omitempty"`
	To           string `json:"to,omitempty"`
	ResourceType string `json:"resourceType,omitempty"`
	Action       string `json:"action,omitempty"`
	Relationship string `json:"relationship,omitempty"`
	VertexType   string `json:"vertexType,omitempty"`
}

// FreshnessMetadata reports snapshot update recency without direct Big Data coupling.
type FreshnessMetadata struct {
	LatestGeneratedAt     *time.Time `json:"latestGeneratedAt"`
	LatestExportedAt      *time.Time `json:"latestExportedAt"`
	AgeSeconds            int64      `json:"ageSeconds"`
	IsStale               bool       `json:"isStale"`
	StaleThresholdSeconds int64      `json:"staleThresholdSeconds"`
	SnapshotCount         int        `json:"snapshotCount"`
}

// SupportedFilters documents filter capabilities backed by the underlying snapshot dataset.
type SupportedFilters struct {
	DateRange       bool   `json:"dateRange"`
	Source          bool   `json:"source"`
	WindowType      bool   `json:"windowType"`
	OperationStatus bool   `json:"operationStatus"`
	ResourceType    bool   `json:"resourceType"`
	Action          bool   `json:"action"`
	Notes           string `json:"notes,omitempty"`
}

// ActivitySummary aggregates KPI totals across selected windows.
type ActivitySummary struct {
	TotalEvents         int64   `json:"totalEvents"`
	SuccessCount        int64   `json:"successCount"`
	FailureCount        int64   `json:"failureCount"`
	DeniedCount         int64   `json:"deniedCount"`
	FilteredEvents      int64   `json:"filteredEvents"`
	SuccessRatePct      float64 `json:"successRatePct"`
	ErrorRatePct        float64 `json:"errorRatePct"`
	AvgDurationMs       float64 `json:"avgDurationMs"`
	MaxThroughputPerSec float64 `json:"maxThroughputPerSec"`
	PeakActiveUsers     int64   `json:"peakActiveUsers"`
	WindowCount         int     `json:"windowCount"`
}

// TimeSeriesPoint represents one Gold windowed KPI snapshot point.
type TimeSeriesPoint struct {
	WindowType             string    `json:"windowType"`
	WindowStart            time.Time `json:"windowStart"`
	WindowEnd              time.Time `json:"windowEnd"`
	EventCount             int64     `json:"eventCount"`
	SuccessCount           int64     `json:"successCount"`
	FailureCount           int64     `json:"failureCount"`
	DeniedCount            int64     `json:"deniedCount"`
	FilteredCount          int64     `json:"filteredCount"`
	SuccessRatePct         float64   `json:"successRatePct"`
	ErrorRatePct           float64   `json:"errorRatePct"`
	AvgDurationMs          float64   `json:"avgDurationMs"`
	ThroughputEventsPerSec float64   `json:"throughputEventsPerSec"`
	ActiveUsers            int64     `json:"activeUsers"`
	GeneratedAt            time.Time `json:"generatedAt"`
}

// ActivityAnalyticsResponse is the read model for activity KPIs and time-series charts.
type ActivityAnalyticsResponse struct {
	TenantID         string                       `json:"tenantId"`
	Source           string                       `json:"source"`
	AppliedFilter    ActivityFilter               `json:"appliedFilter"`
	SupportedFilters SupportedFilters             `json:"supportedFilters"`
	Freshness        FreshnessMetadata            `json:"freshness"`
	Summary          ActivitySummary              `json:"summary"`
	SeriesByWindow   map[string][]TimeSeriesPoint `json:"seriesByWindow"`
	TimeSeries       []TimeSeriesPoint            `json:"timeSeries"`
}

// GraphNode represents a tenant-scoped vertex with GraphFrames & GraphX metrics.
type GraphNode struct {
	ID                    string  `json:"id"`
	VertexType            string  `json:"vertexType"`
	EntityID              string  `json:"entityId"`
	ResourceType          *string `json:"resourceType,omitempty"`
	Label                 string  `json:"label"`
	InDegree              int     `json:"inDegree"`
	OutDegree             int     `json:"outDegree"`
	Degree                int     `json:"degree"`
	AccessedDistinctUsers int     `json:"accessedDistinctUsers"`
	AssignedRoleCount     int     `json:"assignedRoleCount"`
	ComponentID           *string `json:"componentId,omitempty"`
	PageRankScore         float64 `json:"pageRankScore"`
}

// GraphEdge represents a directed relationship in the tenant graph.
type GraphEdge struct {
	Src              string   `json:"src"`
	Dst              string   `json:"dst"`
	Relationship     string   `json:"relationship"`
	IsAuthorizedEdge bool     `json:"isAuthorizedEdge"`
	EventCount       int64    `json:"eventCount"`
	Actions          []string `json:"actions"`
}

// GraphAnomaly represents a detected anomaly review signal from GraphFrames or GraphX.
type GraphAnomaly struct {
	Engine         string `json:"engine"`
	SignalID       string `json:"signalId"`
	SignalType     string `json:"signalType"`
	Classification string `json:"classification"`
	Severity       string `json:"severity"`
	VertexID       string `json:"vertexId"`
	EntityID       string `json:"entityId"`
	MetricValue    int64  `json:"metricValue"`
	Details        string `json:"details"`
}

// GraphSummary holds aggregated GraphFrames + GraphX metrics for the tenant.
type GraphSummary struct {
	SnapshotID              string         `json:"snapshotId"`
	TotalVertices           int            `json:"totalVertices"`
	TotalEdges              int            `json:"totalEdges"`
	VertexCounts            map[string]int `json:"vertexCounts"`
	AvgDegree               float64        `json:"avgDegree"`
	MaxDegree               int            `json:"maxDegree"`
	TotalMotifs             int            `json:"totalMotifs"`
	AuthorizedMotifs        int            `json:"authorizedMotifs"`
	UnauthorizedMotifs      int            `json:"unauthorizedMotifs"`
	ConnectedComponentCount int            `json:"connectedComponentCount"`
	MaxComponentSize        int            `json:"maxComponentSize"`
	DegreeParityMismatches  int            `json:"degreeParityMismatches"`
	PartitionStrategy       string         `json:"partitionStrategy,omitempty"`
	AnomalyCount            int            `json:"anomalyCount"`
	Truncated               bool           `json:"truncated"`
}

// GraphAnalyticsResponse is the read model for interactive graph exploration and metrics.
type GraphAnalyticsResponse struct {
	TenantID               string            `json:"tenantId"`
	Source                 string            `json:"source"`
	AppliedFilter          GraphFilter       `json:"appliedFilter"`
	SupportedFilters       SupportedFilters  `json:"supportedFilters"`
	Freshness              FreshnessMetadata `json:"freshness"`
	Summary                GraphSummary      `json:"summary"`
	AvailableResourceTypes []string          `json:"availableResourceTypes"`
	AvailableActions       []string          `json:"availableActions"`
	Nodes                  []GraphNode       `json:"nodes"`
	Edges                  []GraphEdge       `json:"edges"`
	TopPageRank            []GraphNode       `json:"topPageRank"`
	Anomalies              []GraphAnomaly    `json:"anomalies"`
}

// DemoTenantSummary identifies an isolated synthetic tenant available for academic exploration.
type DemoTenantSummary struct {
	TenantID          string    `json:"tenantId"`
	MetricKeys        []string  `json:"metricKeys"`
	LatestGeneratedAt time.Time `json:"latestGeneratedAt"`
	SnapshotCount     int64     `json:"snapshotCount"`
}
