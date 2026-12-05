import { z } from "zod";

const uuidRegex =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export const contactSchema = z.object({
  id: z.string(),
  tenantId: z.string(),
  companyId: z.string(),
  companyName: z.string(),
  firstName: z.string(),
  lastName: z.string(),
  email: z.string(),
  phone: z.string(),
  jobTitle: z.string(),
  createdAt: z.string(),
  updatedAt: z.string(),
});

export const contactListResultSchema = z.object({
  contacts: z.array(contactSchema),
  total: z.number().int().nonnegative(),
  page: z.number().int().positive(),
  pageSize: z.number().int().positive(),
});

export const contactInputSchema = z.object({
  companyId: z
    .string()
    .trim()
    .toLowerCase()
    .refine(
      (v) => v === "" || uuidRegex.test(v),
      "Selected company must be a valid UUID",
    ),
  firstName: z
    .string()
    .trim()
    .min(1, "First name is required")
    .max(80, "First name must be at most 80 characters"),
  lastName: z
    .string()
    .trim()
    .min(1, "Last name is required")
    .max(80, "Last name must be at most 80 characters"),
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
  jobTitle: z
    .string()
    .trim()
    .max(100, "Job title must be at most 100 characters"),
});
