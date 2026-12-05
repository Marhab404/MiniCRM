import { httpGet } from "@/core/http";
import {
  type DealDetail,
  type DealListFilter,
  type DealListResult,
  type PipelineKPIs,
  dealDetailSchema,
  dealListResultSchema,
  pipelineKPIsSchema,
} from "@/modules/deals";

export async function fetchDeals(
  filter: DealListFilter,
  signal?: AbortSignal,
): Promise<DealListResult> {
  const params = new URLSearchParams();
  if (filter.q) {
    params.set("q", filter.q);
  }
  if (filter.stage) {
    params.set("stage", filter.stage);
  }
  if (filter.companyId) {
    params.set("companyId", filter.companyId);
  }
  if (filter.contactId) {
    params.set("contactId", filter.contactId);
  }
  if (filter.assignedToUserId) {
    params.set("assignedToUserId", filter.assignedToUserId);
  }
  params.set("sortBy", filter.sortBy);
  params.set("sortDir", filter.sortDir);
  params.set("page", String(filter.page));
  params.set("pageSize", String(filter.pageSize));

  const payload = await httpGet<unknown>(
    `/api/v1/workspaces/current/deals?${params.toString()}`,
    { signal },
  );
  return dealListResultSchema.parse(payload);
}

export async function fetchDealDetail(
  dealId: string,
  signal?: AbortSignal,
): Promise<DealDetail> {
  const payload = await httpGet<unknown>(
    `/api/v1/workspaces/current/deals/${encodeURIComponent(dealId)}`,
    { signal },
  );
  return dealDetailSchema.parse(payload);
}

export async function fetchPipelineKPIs(
  signal?: AbortSignal,
): Promise<PipelineKPIs> {
  const payload = await httpGet<unknown>(
    "/api/v1/workspaces/current/deals/summary",
    { signal },
  );
  return pipelineKPIsSchema.parse(payload);
}
