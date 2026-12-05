export type ContactSortBy =
  | "name"
  | "firstName"
  | "lastName"
  | "email"
  | "jobTitle"
  | "createdAt"
  | "updatedAt";

export type SortDir = "asc" | "desc";

export interface CompanyOption {
  id: string;
  name: string;
}

export interface Contact {
  id: string;
  tenantId: string;
  companyId: string;
  companyName: string;
  firstName: string;
  lastName: string;
  email: string;
  phone: string;
  jobTitle: string;
  createdAt: string;
  updatedAt: string;
}

export interface ContactInput {
  companyId: string;
  firstName: string;
  lastName: string;
  email: string;
  phone: string;
  jobTitle: string;
}

export interface ContactListFilter {
  q: string;
  companyId: string;
  sortBy: ContactSortBy;
  sortDir: SortDir;
  page: number;
  pageSize: number;
}

export interface ContactListResult {
  contacts: Contact[];
  total: number;
  page: number;
  pageSize: number;
}
