import { httpGet } from "@/core/http";
import { type HealthReport, healthReportSchema } from "@/modules/health";

export async function fetchHealth(signal?: AbortSignal): Promise<HealthReport> {
  const payload = await httpGet<unknown>("/api/v1/health", { signal });
  return healthReportSchema.parse(payload);
}
