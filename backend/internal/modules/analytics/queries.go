package analytics

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"
)

// Queries encapsulates read-only analytics projections over analytics_snapshots.
type Queries struct {
	reads          ReadPort
	now            func() time.Time
	staleThreshold int64
}

// NewQueries constructs a read-only analytics Queries handler.
func NewQueries(reads ReadPort) *Queries {
	return &Queries{
		reads:          reads,
		now:            func() time.Time { return time.Now().UTC() },
		staleThreshold: DefaultStaleThresholdSeconds,
	}
}

// NewQueriesWithClock constructs Queries with a deterministic clock for tests.
func NewQueriesWithClock(reads ReadPort, now func() time.Time, staleThresholdSeconds int64) *Queries {
	if staleThresholdSeconds <= 0 {
		staleThresholdSeconds = DefaultStaleThresholdSeconds
	}
	return &Queries{
		reads:          reads,
		now:            now,
		staleThreshold: staleThresholdSeconds,
	}
}

// GetWorkspaceActivity returns REAL-only windowed activity analytics scoped to tenantID.
func (q *Queries) GetWorkspaceActivity(
	ctx context.Context,
	tenantID string,
	actorRole string,
	filter ActivityFilter,
) (ActivityAnalyticsResponse, error) {
	if err := requireAnalyticsRole(actorRole); err != nil {
		return ActivityAnalyticsResponse{}, err
	}
	return q.getActivity(ctx, tenantID, SourceReal, filter)
}

// GetWorkspaceGraph returns REAL-only graph metrics, topology, and anomalies scoped to tenantID.
func (q *Queries) GetWorkspaceGraph(
	ctx context.Context,
	tenantID string,
	actorRole string,
	filter GraphFilter,
) (GraphAnalyticsResponse, error) {
	if err := requireAnalyticsRole(actorRole); err != nil {
		return GraphAnalyticsResponse{}, err
	}
	return q.getGraph(ctx, tenantID, SourceReal, filter)
}

// ListDemoTenants lists isolated SIMULATED tenants for academic demonstration.
func (q *Queries) ListDemoTenants(ctx context.Context, actorRole string) ([]DemoTenantSummary, error) {
	if err := requireAnalyticsRole(actorRole); err != nil {
		return nil, err
	}
	tenants, err := q.reads.ListDemoTenants(ctx)
	if err != nil {
		return nil, err
	}
	if tenants == nil {
		tenants = []DemoTenantSummary{}
	}
	return tenants, nil
}

// GetDemoActivity returns SIMULATED-only activity analytics for a validated synthetic demo tenant.
func (q *Queries) GetDemoActivity(
	ctx context.Context,
	demoTenantID string,
	actorRole string,
	filter ActivityFilter,
) (ActivityAnalyticsResponse, error) {
	if err := requireAnalyticsRole(actorRole); err != nil {
		return ActivityAnalyticsResponse{}, err
	}
	cleanID, err := q.validateDemoTenant(ctx, demoTenantID)
	if err != nil {
		return ActivityAnalyticsResponse{}, err
	}
	return q.getActivity(ctx, cleanID, SourceSimulated, filter)
}

// GetDemoGraph returns SIMULATED-only graph analytics for a validated synthetic demo tenant.
func (q *Queries) GetDemoGraph(
	ctx context.Context,
	demoTenantID string,
	actorRole string,
	filter GraphFilter,
) (GraphAnalyticsResponse, error) {
	if err := requireAnalyticsRole(actorRole); err != nil {
		return GraphAnalyticsResponse{}, err
	}
	cleanID, err := q.validateDemoTenant(ctx, demoTenantID)
	if err != nil {
		return GraphAnalyticsResponse{}, err
	}
	return q.getGraph(ctx, cleanID, SourceSimulated, filter)
}

func (q *Queries) validateDemoTenant(ctx context.Context, raw string) (string, error) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	if !isCanonicalUUID(clean) {
		return "", &ValidationErrors{
			Fields: []ValidationError{{Field: "demoTenantId", Message: "demoTenantId must be a valid UUID"}},
		}
	}
	exists, err := q.reads.DemoTenantExists(ctx, clean)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrDemoTenantNotFound
	}
	return clean, nil
}

func (q *Queries) getActivity(
	ctx context.Context,
	tenantID string,
	source string,
	rawFilter ActivityFilter,
) (ActivityAnalyticsResponse, error) {
	norm, fromPtr, toPtr, valErrs := normalizeActivityFilter(rawFilter)
	if len(valErrs) > 0 {
		return ActivityAnalyticsResponse{}, &ValidationErrors{Fields: valErrs}
	}

	keys := metricKeysForWindow(norm.WindowType)
	rows, err := q.reads.QuerySnapshots(ctx, tenantID, source, keys, fromPtr, toPtr)
	if err != nil {
		return ActivityAnalyticsResponse{}, err
	}

	seriesByWindow := map[string][]TimeSeriesPoint{
		WindowTumbling10m:  {},
		WindowSliding10m5m: {},
		WindowSession5m:    {},
	}
	allPoints := make([]TimeSeriesPoint, 0, len(rows))

	var (
		totalEvents    int64
		successCount   int64
		failureCount   int64
		deniedCount    int64
		filteredEvents int64
		weightedDurSum float64
		maxThroughput  float64
		peakUsers      int64
	)

	for _, r := range rows {
		var payload goldMetricPayload
		if err := json.Unmarshal(r.MetricValue, &payload); err != nil {
			continue
		}
		wType := strings.TrimSpace(payload.WindowType)
		if wType == "" {
			wType = windowTypeFromMetricKey(r.MetricKey)
		}
		filtered := selectStatusCount(norm.Status, payload.EventCount, payload.SuccessCount, payload.FailureCount, payload.DeniedCount)
		pt := TimeSeriesPoint{
			WindowType:             wType,
			WindowStart:            r.WindowStart.UTC(),
			WindowEnd:              r.WindowEnd.UTC(),
			EventCount:             payload.EventCount,
			SuccessCount:           payload.SuccessCount,
			FailureCount:           payload.FailureCount,
			DeniedCount:            payload.DeniedCount,
			FilteredCount:          filtered,
			SuccessRatePct:         payload.SuccessRatePct,
			ErrorRatePct:           payload.ErrorRatePct,
			AvgDurationMs:          payload.AvgDurationMs,
			ThroughputEventsPerSec: payload.ThroughputEventsPerSec,
			ActiveUsers:            payload.ActiveUsers,
			GeneratedAt:            r.GeneratedAt.UTC(),
		}

		allPoints = append(allPoints, pt)
		seriesByWindow[wType] = append(seriesByWindow[wType], pt)

		totalEvents += payload.EventCount
		successCount += payload.SuccessCount
		failureCount += payload.FailureCount
		deniedCount += payload.DeniedCount
		filteredEvents += filtered
		weightedDurSum += payload.AvgDurationMs * float64(payload.EventCount)
		if payload.ThroughputEventsPerSec > maxThroughput {
			maxThroughput = payload.ThroughputEventsPerSec
		}
		if payload.ActiveUsers > peakUsers {
			peakUsers = payload.ActiveUsers
		}
	}

	avgDur := 0.0
	successRate := 0.0
	errorRate := 0.0
	if totalEvents > 0 {
		avgDur = round2(weightedDurSum / float64(totalEvents))
		successRate = round2(float64(successCount) * 100.0 / float64(totalEvents))
		errorRate = round2(float64(failureCount+deniedCount) * 100.0 / float64(totalEvents))
	}

	return ActivityAnalyticsResponse{
		TenantID:      tenantID,
		Source:        source,
		AppliedFilter: norm,
		SupportedFilters: SupportedFilters{
			DateRange:       true,
			Source:          true,
			WindowType:      true,
			OperationStatus: true,
			ResourceType:    false,
			Action:          false,
			Notes:           "Gold KPI windows aggregate across tenant activity without per-resource/action dimensions; use Graph Analytics for resourceType and action filtering.",
		},
		Freshness: q.computeFreshness(rows),
		Summary: ActivitySummary{
			TotalEvents:         totalEvents,
			SuccessCount:        successCount,
			FailureCount:        failureCount,
			DeniedCount:         deniedCount,
			FilteredEvents:      filteredEvents,
			SuccessRatePct:      successRate,
			ErrorRatePct:        errorRate,
			AvgDurationMs:       avgDur,
			MaxThroughputPerSec: math.Round(maxThroughput*10000) / 10000,
			PeakActiveUsers:     peakUsers,
			WindowCount:         len(allPoints),
		},
		SeriesByWindow: seriesByWindow,
		TimeSeries:     allPoints,
	}, nil
}

func (q *Queries) getGraph(
	ctx context.Context,
	tenantID string,
	source string,
	rawFilter GraphFilter,
) (GraphAnalyticsResponse, error) {
	norm, fromPtr, toPtr, valErrs := normalizeGraphFilter(rawFilter)
	if len(valErrs) > 0 {
		return GraphAnalyticsResponse{}, &ValidationErrors{Fields: valErrs}
	}

	keys := []string{
		MetricGraphTopology,
		MetricGraphFramesSummary,
		MetricGraphFramesAnomaly,
		MetricGraphXSummary,
		MetricGraphXAnomaly,
	}
	rows, err := q.reads.QuerySnapshots(ctx, tenantID, source, keys, fromPtr, toPtr)
	if err != nil {
		return GraphAnalyticsResponse{}, err
	}

	summary := GraphSummary{
		VertexCounts: map[string]int{},
	}
	nodes := make([]GraphNode, 0)
	edges := make([]GraphEdge, 0)
	topPageRank := make([]GraphNode, 0)
	anomalies := make([]GraphAnomaly, 0)
	availResourceTypes := make([]string, 0)
	availActions := make([]string, 0)

	seenAnomalies := map[string]bool{}
	hasTopology := false

	for _, r := range rows {
		switch r.MetricKey {
		case MetricGraphFramesSummary:
			var p gfSummaryPayload
			if json.Unmarshal(r.MetricValue, &p) == nil {
				if summary.SnapshotID == "" {
					summary.SnapshotID = p.SnapshotID
				}
				summary.TotalVertices = p.TotalVertices
				if len(p.VertexCounts) > 0 {
					summary.VertexCounts = p.VertexCounts
				}
				summary.AvgDegree = p.AvgDegree
				summary.MaxDegree = p.MaxDegree
				summary.TotalMotifs = p.TotalMotifs
				summary.AuthorizedMotifs = p.AuthorizedMotifs
				summary.UnauthorizedMotifs = p.UnauthorizedMotifs
			}
		case MetricGraphXSummary:
			var p gxSummaryPayload
			if json.Unmarshal(r.MetricValue, &p) == nil {
				if summary.SnapshotID == "" {
					summary.SnapshotID = p.SnapshotID
				}
				if summary.TotalVertices == 0 {
					summary.TotalVertices = p.TotalVertices
				}
				summary.ConnectedComponentCount = p.ConnectedComponentCount
				summary.MaxComponentSize = p.MaxComponentSize
				summary.DegreeParityMismatches = p.DegreeParityMismatches
				summary.PartitionStrategy = p.PartitionStrategy
				for _, tp := range p.TopPageRankVertices {
					topPageRank = append(topPageRank, GraphNode{
						ID:            tp.VertexType + ":" + tp.EntityID,
						VertexType:    tp.VertexType,
						EntityID:      tp.EntityID,
						Label:         tp.EntityID,
						PageRankScore: tp.PageRankScore,
					})
				}
			}
		case MetricGraphFramesAnomaly, MetricGraphXAnomaly:
			engine := "GraphFrames"
			if r.MetricKey == MetricGraphXAnomaly {
				engine = "GraphX"
			}
			var p anomalyPayload
			if json.Unmarshal(r.MetricValue, &p) == nil {
				for _, s := range p.Signals {
					dedupKey := engine + "|" + s.SignalID
					if seenAnomalies[dedupKey] {
						continue
					}
					seenAnomalies[dedupKey] = true
					anomalies = append(anomalies, GraphAnomaly{
						Engine:         engine,
						SignalID:       s.SignalID,
						SignalType:     s.SignalType,
						Classification: p.Classification,
						Severity:       s.Severity,
						VertexID:       s.VertexID,
						EntityID:       s.EntityID,
						MetricValue:    s.MetricValue,
						Details:        s.Details,
					})
				}
			}
		case MetricGraphTopology:
			var p topologyPayload
			if json.Unmarshal(r.MetricValue, &p) == nil {
				hasTopology = true
				if summary.SnapshotID == "" {
					summary.SnapshotID = p.SnapshotID
				}
				summary.TotalEdges = p.TotalEdges
				summary.Truncated = p.Truncated
				availResourceTypes = p.ResourceTypes
				availActions = p.Actions
				nodes = make([]GraphNode, 0, len(p.Nodes))
				for _, n := range p.Nodes {
					nodes = append(nodes, GraphNode{
						ID:                    n.ID,
						VertexType:            n.VertexType,
						EntityID:              n.EntityID,
						ResourceType:          n.ResourceType,
						Label:                 n.Label,
						InDegree:              n.InDegree,
						OutDegree:             n.OutDegree,
						Degree:                n.Degree,
						AccessedDistinctUsers: n.AccessedDistinctUsers,
						AssignedRoleCount:     n.AssignedRoleCount,
						ComponentID:           n.ComponentID,
						PageRankScore:         n.PageRankScore,
					})
				}
				edges = make([]GraphEdge, 0, len(p.Edges))
				for _, e := range p.Edges {
					actions := e.Actions
					if actions == nil {
						actions = []string{}
					}
					edges = append(edges, GraphEdge{
						Src:              e.Src,
						Dst:              e.Dst,
						Relationship:     e.Relationship,
						IsAuthorizedEdge: e.IsAuthorizedEdge,
						EventCount:       e.EventCount,
						Actions:          actions,
					})
				}
			}
		}
	}

	if hasTopology && len(nodes) > 0 {
		sortedPR := make([]GraphNode, len(nodes))
		copy(sortedPR, nodes)
		sort.Slice(sortedPR, func(i, j int) bool {
			if sortedPR[i].PageRankScore != sortedPR[j].PageRankScore {
				return sortedPR[i].PageRankScore > sortedPR[j].PageRankScore
			}
			return sortedPR[i].ID < sortedPR[j].ID
		})
		if len(sortedPR) > 10 {
			sortedPR = sortedPR[:10]
		}
		topPageRank = sortedPR
	}

	filteredNodes, filteredEdges, filteredAnomalies := applyGraphFilters(nodes, edges, anomalies, norm)
	if !hasTopology && len(filteredNodes) == 0 && len(topPageRank) > 0 {
		filteredNodes = topPageRank
	}
	if summary.TotalEdges == 0 {
		summary.TotalEdges = len(filteredEdges)
	}
	summary.AnomalyCount = len(filteredAnomalies)

	return GraphAnalyticsResponse{
		TenantID:      tenantID,
		Source:        source,
		AppliedFilter: norm,
		SupportedFilters: SupportedFilters{
			DateRange:       true,
			Source:          true,
			WindowType:      false,
			OperationStatus: false,
			ResourceType:    hasTopology || len(anomalies) > 0,
			Action:          hasTopology || len(anomalies) > 0,
			Notes:           "Graph edges reflect SUCCESS non-login access and RBAC CAN_ACCESS permissions; filter by resourceType, action, relationship, vertexType, and snapshot date range.",
		},
		Freshness:              q.computeFreshness(rows),
		Summary:                summary,
		AvailableResourceTypes: nonNilStrings(availResourceTypes),
		AvailableActions:       nonNilStrings(availActions),
		Nodes:                  filteredNodes,
		Edges:                  filteredEdges,
		TopPageRank:            topPageRank,
		Anomalies:              filteredAnomalies,
	}, nil
}

func (q *Queries) computeFreshness(rows []SnapshotRecord) FreshnessMetadata {
	if len(rows) == 0 {
		return FreshnessMetadata{
			IsStale:               true,
			StaleThresholdSeconds: q.staleThreshold,
			SnapshotCount:         0,
		}
	}

	var maxGen, maxExp time.Time
	for _, r := range rows {
		g := r.GeneratedAt.UTC()
		e := r.ExportedAt.UTC()
		if maxGen.IsZero() || g.After(maxGen) {
			maxGen = g
		}
		if maxExp.IsZero() || e.After(maxExp) {
			maxExp = e
		}
	}
	age := int64(q.now().UTC().Sub(maxGen).Seconds())
	if age < 0 {
		age = 0
	}
	return FreshnessMetadata{
		LatestGeneratedAt:     &maxGen,
		LatestExportedAt:      &maxExp,
		AgeSeconds:            age,
		IsStale:               age > q.staleThreshold,
		StaleThresholdSeconds: q.staleThreshold,
		SnapshotCount:         len(rows),
	}
}

func applyGraphFilters(
	nodes []GraphNode,
	edges []GraphEdge,
	anomalies []GraphAnomaly,
	f GraphFilter,
) ([]GraphNode, []GraphEdge, []GraphAnomaly) {
	if f.ResourceType == "" && f.Action == "" && f.Relationship == "" && f.VertexType == "" {
		return nonNilNodes(nodes), nonNilEdges(edges), nonNilAnomalies(anomalies)
	}

	nodeMap := make(map[string]GraphNode, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = n
	}

	survivingEdges := make([]GraphEdge, 0, len(edges))
	connectedIDs := make(map[string]bool)
	for _, e := range edges {
		if f.Relationship != "" && e.Relationship != f.Relationship {
			continue
		}
		if f.Action != "" && !containsFold(e.Actions, f.Action) {
			continue
		}
		if f.ResourceType != "" {
			srcMatch := nodeMatchesResourceType(nodeMap[e.Src], f.ResourceType)
			dstMatch := nodeMatchesResourceType(nodeMap[e.Dst], f.ResourceType)
			if !srcMatch && !dstMatch {
				continue
			}
		}
		survivingEdges = append(survivingEdges, e)
		connectedIDs[e.Src] = true
		connectedIDs[e.Dst] = true
	}

	survivingNodes := make([]GraphNode, 0, len(nodes))
	for _, n := range nodes {
		if f.VertexType != "" && n.VertexType != f.VertexType {
			continue
		}
		if f.ResourceType != "" {
			if n.VertexType == "RESOURCE" && !nodeMatchesResourceType(n, f.ResourceType) {
				continue
			}
			if n.VertexType != "RESOURCE" && len(edges) > 0 && !connectedIDs[n.ID] {
				continue
			}
		}
		if f.Action != "" && len(edges) > 0 && !connectedIDs[n.ID] {
			continue
		}
		if f.Relationship != "" && len(edges) > 0 && !connectedIDs[n.ID] {
			continue
		}
		survivingNodes = append(survivingNodes, n)
	}

	allowedNodeIDs := make(map[string]bool, len(survivingNodes))
	for _, n := range survivingNodes {
		allowedNodeIDs[n.ID] = true
	}
	finalEdges := make([]GraphEdge, 0, len(survivingEdges))
	for _, e := range survivingEdges {
		if allowedNodeIDs[e.Src] && allowedNodeIDs[e.Dst] {
			finalEdges = append(finalEdges, e)
		}
	}

	survivingAnomalies := make([]GraphAnomaly, 0, len(anomalies))
	for _, a := range anomalies {
		if f.ResourceType != "" && !strings.Contains(strings.ToLower(a.Details+" "+a.VertexID+" "+a.EntityID), f.ResourceType) {
			continue
		}
		if f.Action != "" && !strings.Contains(strings.ToLower(a.Details), f.Action) {
			continue
		}
		survivingAnomalies = append(survivingAnomalies, a)
	}

	return survivingNodes, finalEdges, survivingAnomalies
}

func nodeMatchesResourceType(n GraphNode, rtype string) bool {
	if n.ResourceType != nil && strings.EqualFold(*n.ResourceType, rtype) {
		return true
	}
	return strings.Contains(strings.ToLower(n.ID), ":resource:"+rtype+":")
}

func containsFold(items []string, target string) bool {
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item), target) {
			return true
		}
	}
	return false
}

func requireAnalyticsRole(role string) error {
	if role != "ADMIN" && role != "MANAGER" {
		return ErrForbidden
	}
	return nil
}

func normalizeActivityFilter(raw ActivityFilter) (ActivityFilter, *time.Time, *time.Time, []ValidationError) {
	var errs []ValidationError

	wType := strings.ToLower(strings.TrimSpace(raw.WindowType))
	if wType == "" {
		wType = WindowAll
	}
	switch wType {
	case WindowAll, WindowTumbling10m, WindowSliding10m5m, WindowSession5m:
	default:
		errs = append(errs, ValidationError{Field: "windowType", Message: "windowType must be all, tumbling_10m, sliding_10m_5m, or session_5m"})
	}

	status := strings.ToUpper(strings.TrimSpace(raw.Status))
	if status == "" {
		status = StatusAll
	}
	switch status {
	case StatusAll, StatusSuccess, StatusFailure, StatusDenied:
	default:
		errs = append(errs, ValidationError{Field: "status", Message: "status must be ALL, SUCCESS, FAILURE, or DENIED"})
	}

	fromPtr, toPtr, dateErrs := parseDateRange(raw.From, raw.To)
	errs = append(errs, dateErrs...)

	return ActivityFilter{
		WindowType: wType,
		Status:     status,
		From:       strings.TrimSpace(raw.From),
		To:         strings.TrimSpace(raw.To),
	}, fromPtr, toPtr, errs
}

func normalizeGraphFilter(raw GraphFilter) (GraphFilter, *time.Time, *time.Time, []ValidationError) {
	var errs []ValidationError

	rtype := strings.ToLower(strings.TrimSpace(raw.ResourceType))
	if len(rtype) > 64 {
		errs = append(errs, ValidationError{Field: "resourceType", Message: "resourceType must be at most 64 characters"})
	}
	action := strings.ToLower(strings.TrimSpace(raw.Action))
	if len(action) > 100 {
		errs = append(errs, ValidationError{Field: "action", Message: "action must be at most 100 characters"})
	}

	rel := strings.ToUpper(strings.TrimSpace(raw.Relationship))
	if rel != "" && rel != "HAS_ROLE" && rel != "CAN_ACCESS" && rel != "ACCESSED" {
		errs = append(errs, ValidationError{Field: "relationship", Message: "relationship must be HAS_ROLE, CAN_ACCESS, or ACCESSED"})
	}

	vtype := strings.ToUpper(strings.TrimSpace(raw.VertexType))
	if vtype != "" && vtype != "USER" && vtype != "ROLE" && vtype != "RESOURCE" {
		errs = append(errs, ValidationError{Field: "vertexType", Message: "vertexType must be USER, ROLE, or RESOURCE"})
	}

	fromPtr, toPtr, dateErrs := parseDateRange(raw.From, raw.To)
	errs = append(errs, dateErrs...)

	return GraphFilter{
		From:         strings.TrimSpace(raw.From),
		To:           strings.TrimSpace(raw.To),
		ResourceType: rtype,
		Action:       action,
		Relationship: rel,
		VertexType:   vtype,
	}, fromPtr, toPtr, errs
}

func parseDateRange(rawFrom, rawTo string) (*time.Time, *time.Time, []ValidationError) {
	var errs []ValidationError
	var fromPtr, toPtr *time.Time

	if strings.TrimSpace(rawFrom) != "" {
		t, err := parseTimestampOrDate(rawFrom, false)
		if err != nil {
			errs = append(errs, ValidationError{Field: "from", Message: "from must be RFC3339 or YYYY-MM-DD"})
		} else {
			fromPtr = &t
		}
	}
	if strings.TrimSpace(rawTo) != "" {
		t, err := parseTimestampOrDate(rawTo, true)
		if err != nil {
			errs = append(errs, ValidationError{Field: "to", Message: "to must be RFC3339 or YYYY-MM-DD"})
		} else {
			toPtr = &t
		}
	}
	if fromPtr != nil && toPtr != nil && toPtr.Before(*fromPtr) {
		errs = append(errs, ValidationError{Field: "to", Message: "to must be greater than or equal to from"})
	}
	return fromPtr, toPtr, errs
}

func parseTimestampOrDate(raw string, endOfDay bool) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	if d, err := time.Parse("2006-01-02", s); err == nil {
		if endOfDay {
			return d.UTC().Add(24*time.Hour - time.Nanosecond), nil
		}
		return d.UTC(), nil
	}
	return time.Time{}, ErrForbidden
}

func metricKeysForWindow(windowType string) []string {
	switch windowType {
	case WindowTumbling10m:
		return []string{MetricGoldTumbling10m}
	case WindowSliding10m5m:
		return []string{MetricGoldSliding10m5m}
	case WindowSession5m:
		return []string{MetricGoldSession5m}
	default:
		return []string{MetricGoldTumbling10m, MetricGoldSliding10m5m, MetricGoldSession5m}
	}
}

func windowTypeFromMetricKey(key string) string {
	switch key {
	case MetricGoldTumbling10m:
		return WindowTumbling10m
	case MetricGoldSliding10m5m:
		return WindowSliding10m5m
	case MetricGoldSession5m:
		return WindowSession5m
	default:
		return key
	}
}

func selectStatusCount(status string, total, success, failure, denied int64) int64 {
	switch status {
	case StatusSuccess:
		return success
	case StatusFailure:
		return failure
	case StatusDenied:
		return denied
	default:
		return total
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func isCanonicalUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return false
			}
		}
	}
	return true
}

func nonNilNodes(v []GraphNode) []GraphNode {
	if v == nil {
		return []GraphNode{}
	}
	return v
}

func nonNilEdges(v []GraphEdge) []GraphEdge {
	if v == nil {
		return []GraphEdge{}
	}
	return v
}

func nonNilAnomalies(v []GraphAnomaly) []GraphAnomaly {
	if v == nil {
		return []GraphAnomaly{}
	}
	return v
}

func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

type goldMetricPayload struct {
	WindowType             string  `json:"window_type"`
	EventCount             int64   `json:"event_count"`
	SuccessCount           int64   `json:"success_count"`
	FailureCount           int64   `json:"failure_count"`
	DeniedCount            int64   `json:"denied_count"`
	SuccessRatePct         float64 `json:"success_rate_pct"`
	ErrorRatePct           float64 `json:"error_rate_pct"`
	AvgDurationMs          float64 `json:"avg_duration_ms"`
	ThroughputEventsPerSec float64 `json:"throughput_events_per_sec"`
	ActiveUsers            int64   `json:"active_users"`
}

type gfSummaryPayload struct {
	SnapshotID         string         `json:"snapshot_id"`
	TotalVertices      int            `json:"total_vertices"`
	VertexCounts       map[string]int `json:"vertex_counts"`
	AvgDegree          float64        `json:"avg_degree"`
	MaxDegree          int            `json:"max_degree"`
	TotalMotifs        int            `json:"total_motifs"`
	AuthorizedMotifs   int            `json:"authorized_motifs"`
	UnauthorizedMotifs int            `json:"unauthorized_motifs"`
}

type gxSummaryPayload struct {
	SnapshotID              string `json:"snapshot_id"`
	TotalVertices           int    `json:"total_vertices"`
	ConnectedComponentCount int    `json:"connected_component_count"`
	MaxComponentSize        int    `json:"max_component_size"`
	DegreeParityMismatches  int    `json:"degree_parity_mismatches"`
	PartitionStrategy       string `json:"partition_strategy"`
	TopPageRankVertices     []struct {
		VertexType    string  `json:"vertex_type"`
		EntityID      string  `json:"entity_id"`
		PageRankScore float64 `json:"pagerank_score"`
	} `json:"top_pagerank_vertices"`
}

type anomalyPayload struct {
	Classification string `json:"classification"`
	Signals        []struct {
		SignalID    string `json:"signal_id"`
		SignalType  string `json:"signal_type"`
		Severity    string `json:"severity"`
		VertexID    string `json:"vertex_id"`
		EntityID    string `json:"entity_id"`
		MetricValue int64  `json:"metric_value"`
		Details     string `json:"details"`
	} `json:"signals"`
}

type topologyNodePayload struct {
	ID                    string  `json:"id"`
	VertexType            string  `json:"vertex_type"`
	EntityID              string  `json:"entity_id"`
	ResourceType          *string `json:"resource_type"`
	Label                 string  `json:"label"`
	InDegree              int     `json:"in_degree"`
	OutDegree             int     `json:"out_degree"`
	Degree                int     `json:"degree"`
	AccessedDistinctUsers int     `json:"accessed_distinct_users"`
	AssignedRoleCount     int     `json:"assigned_role_count"`
	ComponentID           *string `json:"component_id"`
	PageRankScore         float64 `json:"pagerank_score"`
}

type topologyEdgePayload struct {
	Src              string   `json:"src"`
	Dst              string   `json:"dst"`
	Relationship     string   `json:"relationship"`
	IsAuthorizedEdge bool     `json:"is_authorized_edge"`
	EventCount       int64    `json:"event_count"`
	Actions          []string `json:"actions"`
}

type topologyPayload struct {
	SnapshotID    string                `json:"snapshot_id"`
	Truncated     bool                  `json:"truncated"`
	TotalEdges    int                   `json:"total_edges"`
	ResourceTypes []string              `json:"resource_types"`
	Actions       []string              `json:"actions"`
	Nodes         []topologyNodePayload `json:"nodes"`
	Edges         []topologyEdgePayload `json:"edges"`
}
