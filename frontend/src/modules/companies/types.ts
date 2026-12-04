export type CompanySortBy = "name" | "industry" | "createdAt" | "updatedAt";
export type SortDir = "asc" | "desc";

export interface Company {
  id: string;
  tenantId: string;
  name: string;
  industry: string;
  website: string;
  email: string;
  phone: string;
  address: string;
  createdAt: string;
  updatedAt: string;
}

export interface CompanyInput {
  name: string;
  industry: string;
  website: string;
  email: string;
  phone: string;
  address: string;
}

export interface CompanyListFilter {
  q: string;
  industry: string;
  sortBy: CompanySortBy;
  sortDir: SortDir;
  page: number;
  pageSize: number;
}

export interface CompanyListResult {
  companies: Company[];
  total: number;
  page: number;
  pageSize: number;
}
