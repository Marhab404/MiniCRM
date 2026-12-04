import { httpDelete, httpPatch, httpPost } from "@/core/http";
import {
  type Company,
  type CompanyInput,
  companyInputSchema,
  companySchema,
} from "@/modules/companies";

export async function createCompany(input: CompanyInput): Promise<Company> {
  const valid = companyInputSchema.parse(input);
  const payload = await httpPost<unknown>(
    "/api/v1/workspaces/current/companies",
    valid,
  );
  return companySchema.parse(payload);
}

export async function updateCompany(
  companyId: string,
  input: CompanyInput,
): Promise<Company> {
  const valid = companyInputSchema.parse(input);
  const payload = await httpPatch<unknown>(
    `/api/v1/workspaces/current/companies/${encodeURIComponent(companyId)}`,
    valid,
  );
  return companySchema.parse(payload);
}

export async function deleteCompany(companyId: string): Promise<void> {
  await httpDelete<void>(
    `/api/v1/workspaces/current/companies/${encodeURIComponent(companyId)}`,
  );
}
