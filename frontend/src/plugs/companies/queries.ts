import { httpGet } from "@/core/http";
import {
  type Company,
  type CompanyListFilter,
  type CompanyListResult,
  companyListResultSchema,
  companySchema,
} from "@/modules/companies";

export async function fetchCompanies(
  filter: CompanyListFilter,
  signal?: AbortSignal,
): Promise<CompanyListResult> {
  const params = new URLSearchParams();
  if (filter.q) {
    params.set("q", filter.q);
  }
  if (filter.industry) {
    params.set("industry", filter.industry);
  }
  params.set("sortBy", filter.sortBy);
  params.set("sortDir", filter.sortDir);
  params.set("page", String(filter.page));
  params.set("pageSize", String(filter.pageSize));

  const payload = await httpGet<unknown>(
    `/api/v1/workspaces/current/companies?${params.toString()}`,
    { signal },
  );
  return companyListResultSchema.parse(payload);
}

export async function fetchCompanyById(
  companyId: string,
  signal?: AbortSignal,
): Promise<Company> {
  const payload = await httpGet<unknown>(
    `/api/v1/workspaces/current/companies/${encodeURIComponent(companyId)}`,
    { signal },
  );
  return companySchema.parse(payload);
}
