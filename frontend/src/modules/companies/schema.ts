import { z } from "zod";

export const companySchema = z.object({
  id: z.string(),
  tenantId: z.string(),
  name: z.string(),
  industry: z.string(),
  website: z.string(),
  email: z.string(),
  phone: z.string(),
  address: z.string(),
  createdAt: z.string(),
  updatedAt: z.string(),
});

export const companyListResultSchema = z.object({
  companies: z.array(companySchema),
  total: z.number().int().nonnegative(),
  page: z.number().int().positive(),
  pageSize: z.number().int().positive(),
});

export const companyInputSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Company name is required")
    .max(120, "Company name must be at most 120 characters"),
  industry: z.string().trim().max(80, "Industry must be at most 80 characters"),
  website: z
    .string()
    .trim()
    .max(255, "Website must be at most 255 characters")
    .refine(
      (v) => v === "" || /^https?:\/\/[^/\s]+/i.test(v),
      "Website must be a valid http:// or https:// URL",
    ),
  email: z
    .string()
    .trim()
    .toLowerCase()
    .max(254, "Email must be at most 254 characters")
    .refine(
      (v) => v === "" || z.string().email().safeParse(v).success,
      "Enter a valid email address",
    ),
  phone: z.string().trim().max(40, "Phone must be at most 40 characters"),
  address: z.string().trim().max(300, "Address must be at most 300 characters"),
});
