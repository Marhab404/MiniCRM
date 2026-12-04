export type AuditStatus = "SUCCESS" | "FAILURE" | "DENIED";

export interface AuditEvent {
  event_id: string;
  tenant_id: string | null;
  user_id: string | null;
  role_id: string | null;
  resource_id: string | null;
  resource_type: string;
  action: string;
  status: AuditStatus;
  error_code: string | null;
  duration_ms: number;
  event_time: string;
}

export interface AuditListFilter {
  status: "" | AuditStatus;
  resourceType: string;
  action: string;
  page: number;
  pageSize: number;
}

export interface AuditListResult {
  events: AuditEvent[];
  total: number;
  page: number;
  pageSize: number;
}
