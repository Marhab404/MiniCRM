import { z } from "zod";

export const healthReportSchema = z.object({
  status: z.literal("ok"),
  service: z.string().min(1),
  environment: z.string().min(1),
  timestamp: z.string().min(1),
});
