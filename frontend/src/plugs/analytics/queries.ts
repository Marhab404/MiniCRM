import { httpGet } from "@/core/http";
import {
  type ActivityAnalyticsResponse,
  type ActivityFilter,
  type DemoTenantsResponse,
  type GraphAnalyticsResponse,
  type GraphFilter,
  activityAnalyticsResponseSchema,
  demoTenantsResponseSchema,
  graphAnalyticsResponseSchema,
} from "@/modules/analytics";

function buildActivityParams(
  filter: ActivityFilter,
  demoTenantId?: string,
): string {
  const params = new URLSearchParams();
  if (demoTenantId) {
    params.set("demoTenantId", demoTenantId);
  }
  params.set("windowType", filter.windowType);
  params.set("status", filter.status);
  if (filter.from) {
    params.set("from", filter.from);
  }
  if (filter.to) {
    params.set("to", filter.to);
  }
  return params.toString();
}

function buildGraphParams(filter: GraphFilter, demoTenantId?: string): string {
  const params = new URLSearchParams();
  if (demoTenantId) {
    params.set("demoTenantId", demoTenantId);
  }
  if (filter.from) {
    params.set("from", filter.from);
  }
  if (filter.to) {
    params.set("to", filter.to);
  }
  if (filter.resourceType) {
    params.set("resourceType", filter.resourceType);
  }
  if (filter.action) {
    params.set("action", filter.action);
  }
  if (filter.relationship) {
    params.set("relationship", filter.relationship);
  }
  if (filter.vertexType) {
    params.set("vertexType", filter.vertexType);
  }
  return params.toString();
}

export async function fetchDemoTenants(
  signal?: AbortSignal,
): Promise<DemoTenantsResponse> {
  const payload = await httpGet<unknown>("/api/v1/analytics/demo/tenants", {
    signal,
  });
  return demoTenantsResponseSchema.parse(payload);
}

export async function fetchWorkspaceActivityAnalytics(
  filter: ActivityFilter,
  signal?: AbortSignal,
): Promise<ActivityAnalyticsResponse> {
  const query = buildActivityParams(filter);
  const payload = await httpGet<unknown>(
    `/api/v1/workspaces/current/analytics/activity?${query}`,
    { signal },
  );
  return activityAnalyticsResponseSchema.parse(payload);
}

export async function fetchWorkspaceGraphAnalytics(
  filter: GraphFilter,
  signal?: AbortSignal,
): Promise<GraphAnalyticsResponse> {
  const query = buildGraphParams(filter);
  const payload = await httpGet<unknown>(
    `/api/v1/workspaces/current/analytics/graph?${query}`,
    { signal },
  );
  return graphAnalyticsResponseSchema.parse(payload);
}

export async function fetchDemoActivityAnalytics(
  demoTenantId: string,
  filter: ActivityFilter,
  signal?: AbortSignal,
): Promise<ActivityAnalyticsResponse> {
  const query = buildActivityParams(filter, demoTenantId);
  const payload = await httpGet<unknown>(
    `/api/v1/analytics/demo/activity?${query}`,
    { signal },
  );
  return activityAnalyticsResponseSchema.parse(payload);
}

export async function fetchDemoGraphAnalytics(
  demoTenantId: string,
  filter: GraphFilter,
  signal?: AbortSignal,
): Promise<GraphAnalyticsResponse> {
  const query = buildGraphParams(filter, demoTenantId);
  const payload = await httpGet<unknown>(
    `/api/v1/analytics/demo/graph?${query}`,
    { signal },
  );
  return graphAnalyticsResponseSchema.parse(payload);
}
