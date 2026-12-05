export const DEAL_STAGES = [
  "NEW",
  "CONTACTED",
  "NEGOTIATION",
  "WON",
  "LOST",
] as const;

export type DealStage = (typeof DEAL_STAGES)[number];

export const DEAL_STAGE_META: Record<
  DealStage,
  {
    label: string;
    color: "default" | "accent" | "warning" | "success" | "danger";
  }
> = {
  NEW: { label: "New", color: "default" },
  CONTACTED: { label: "Contacted", color: "accent" },
  NEGOTIATION: { label: "Negotiation", color: "warning" },
  WON: { label: "Won", color: "success" },
  LOST: { label: "Lost", color: "danger" },
};

export function isClosedStage(stage: DealStage): boolean {
  return stage === "WON" || stage === "LOST";
}

export function formatCurrencyCents(amountCents: number): string {
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(amountCents / 100);
}

export interface SelectOption {
  id: string;
  label: string;
}

export interface Deal {
  id: string;
  tenantId: string;
  title: string;
  stage: DealStage;
  amountCents: number;
  expectedCloseDate: string;
  closedAt?: string | null;
  assignedToUserId: string;
  assignedToName: string;
  companyId: string;
  companyName: string;
  contactId: string;
  contactName: string;
  createdAt: string;
  updatedAt: string;
}

export interface DealStatusHistory {
  id: string;
  dealId: string;
  fromStage: string;
  toStage: string;
  changedByUserId: string;
  changedByName: string;
  changedAt: string;
}

export interface DealDetail {
  deal: Deal;
  history: DealStatusHistory[];
}

export interface DealInput {
  title: string;
  stage: DealStage;
  amountCents: number;
  expectedCloseDate: string;
  assignedToUserId: string;
  companyId: string;
  contactId: string;
}

export interface PipelineKPIs {
  totalDeals: number;
  openDeals: number;
  wonDeals: number;
  lostDeals: number;
  totalValueCents: number;
  openValueCents: number;
  wonValueCents: number;
  conversionRate: number;
}

export type DealSortBy =
  | "title"
  | "stage"
  | "amountCents"
  | "expectedCloseDate"
  | "createdAt"
  | "updatedAt";

export type SortDir = "asc" | "desc";

export interface DealListFilter {
  q: string;
  stage: DealStage | "";
  companyId: string;
  contactId: string;
  assignedToUserId: string;
  sortBy: DealSortBy;
  sortDir: SortDir;
  page: number;
  pageSize: number;
}

export interface DealListResult {
  deals: Deal[];
  total: number;
  page: number;
  pageSize: number;
}
