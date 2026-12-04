import { httpGet } from "@/core/http";
import {
  type AuditListFilter,
  type AuditListResult,
  auditListResultSchema,
} from "@/modules/audit";

export async function fetchAuditEvents(
  filter: AuditListFilter,
  signal?: AbortSignal,
): Promise<AuditListResult> {
  const params = new URLSearchParams();
  if (filter.status) {
    params.set("status", filter.status);
  }
  if (filter.resourceType) {
    params.set("resourceType", filter.resourceType);
  }
  if (filter.action) {
    params.set("action", filter.action);
  }
  params.set("page", String(filter.page));
  params.set("pageSize", String(filter.pageSize));

  const payload = await httpGet<unknown>(
    `/api/v1/workspaces/current/audit?${params.toString()}`,
    { signal },
  );
  return auditListResultSchema.parse(payload);
}
