import { z } from "zod";

export const auditStatusSchema = z.enum(["SUCCESS", "FAILURE", "DENIED"]);

export const auditEventSchema = z.object({
  event_id: z.string(),
  tenant_id: z.string().nullable(),
  user_id: z.string().nullable(),
  role_id: z.string().nullable(),
  resource_id: z.string().nullable(),
  resource_type: z.string(),
  action: z.string(),
  status: auditStatusSchema,
  error_code: z.string().nullable(),
  duration_ms: z.number().int().nonnegative(),
  event_time: z.string(),
});

export const auditListResultSchema = z.object({
  events: z.array(auditEventSchema),
  total: z.number().int().nonnegative(),
  page: z.number().int().positive(),
  pageSize: z.number().int().positive(),
});
