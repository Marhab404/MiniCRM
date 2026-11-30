import { z } from "zod";

const publicConfigSchema = z.object({
  apiBaseUrl: z.string().url("NEXT_PUBLIC_API_BASE_URL must be a valid URL"),
  apiTimeoutMs: z.coerce
    .number()
    .int()
    .positive("NEXT_PUBLIC_API_TIMEOUT_MS must be a positive integer"),
});

export type PublicConfig = z.infer<typeof publicConfigSchema>;

export function loadPublicConfig(): PublicConfig {
  return publicConfigSchema.parse({
    apiBaseUrl:
      process.env.NEXT_PUBLIC_API_BASE_URL?.trim() || "http://localhost:8080",
    apiTimeoutMs: process.env.NEXT_PUBLIC_API_TIMEOUT_MS?.trim() || "5000",
  });
}

export const publicConfig: PublicConfig = loadPublicConfig();
