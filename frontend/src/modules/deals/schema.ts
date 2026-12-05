import { z } from "zod";
import { DEAL_STAGES, type DealInput } from "./types";

const uuidRegex =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const dateRegex = /^\d{4}-\d{2}-\d{2}$/;
const dollarRegex = /^\d+(\.\d{1,2})?$/;

export const dealSchema = z.object({
  id: z.string().uuid(),
  tenantId: z.string().uuid(),
  title: z.string(),
  stage: z.enum(DEAL_STAGES),
  amountCents: z.number().int(),
  expectedCloseDate: z.string(),
  closedAt: z.string().nullable().optional(),
  assignedToUserId: z.string(),
  assignedToName: z.string(),
  companyId: z.string(),
  companyName: z.string(),
  contactId: z.string(),
  contactName: z.string(),
  createdAt: z.string(),
  updatedAt: z.string(),
});

export const dealStatusHistorySchema = z.object({
  id: z.string().uuid(),
  dealId: z.string().uuid(),
  fromStage: z.string(),
  toStage: z.string(),
  changedByUserId: z.string(),
  changedByName: z.string(),
  changedAt: z.string(),
});

export const dealDetailSchema = z.object({
  deal: dealSchema,
  history: z.array(dealStatusHistorySchema),
});

export const dealListResultSchema = z.object({
  deals: z.array(dealSchema),
  total: z.number().int(),
  page: z.number().int(),
  pageSize: z.number().int(),
});

export const pipelineKPIsSchema = z.object({
  totalDeals: z.number().int(),
  openDeals: z.number().int(),
  wonDeals: z.number().int(),
  lostDeals: z.number().int(),
  totalValueCents: z.number().int(),
  openValueCents: z.number().int(),
  wonValueCents: z.number().int(),
  conversionRate: z.number(),
});

function optionalUuid(label: string) {
  return z
    .string()
    .trim()
    .transform((val) => val.toLowerCase())
    .refine((val) => val === "" || uuidRegex.test(val), {
      message: `${label} must be a valid UUID`,
    });
}

export function parseDollarsToCents(raw: string): number | null {
  const trimmed = raw.trim();
  if (trimmed === "") {
    return 0;
  }
  if (!dollarRegex.test(trimmed)) {
    return null;
  }
  const cents = Math.round(Number(trimmed) * 100);
  if (!Number.isSafeInteger(cents) || cents < 0) {
    return null;
  }
  return cents;
}

export const dealInputSchema = z
  .object({
    title: z
      .string()
      .trim()
      .min(1, "Deal title is required")
      .max(200, "Deal title must be at most 200 characters"),
    stage: z.enum(DEAL_STAGES),
    amountCents: z
      .number()
      .int("Deal amount must be whole cents")
      .min(0, "Deal amount cannot be negative"),
    expectedCloseDate: z
      .string()
      .trim()
      .refine((val) => val === "" || dateRegex.test(val), {
        message: "Expected closing date must be in YYYY-MM-DD format",
      }),
    assignedToUserId: optionalUuid("Assigned member"),
    companyId: optionalUuid("Company"),
    contactId: optionalUuid("Contact"),
  })
  .superRefine((data, ctx) => {
    if (data.stage === "WON" && data.amountCents <= 0) {
      ctx.addIssue({
        code: "custom",
        path: ["amountCents"],
        message: "Won deal amount must be greater than zero",
      });
    }
  });

export function validateDealFormValues(values: {
  title: string;
  stage: string;
  amountDollars: string;
  expectedCloseDate: string;
  assignedToUserId: string;
  companyId: string;
  contactId: string;
}):
  | { success: true; data: DealInput }
  | { success: false; fieldErrors: Record<string, string> } {
  const parsedCents = parseDollarsToCents(values.amountDollars);
  if (parsedCents === null) {
    return {
      success: false,
      fieldErrors: {
        amountDollars:
          "Enter a valid non-negative USD amount (up to 2 decimals)",
      },
    };
  }

  const parsed = dealInputSchema.safeParse({
    title: values.title,
    stage: values.stage,
    amountCents: parsedCents,
    expectedCloseDate: values.expectedCloseDate,
    assignedToUserId: values.assignedToUserId,
    companyId: values.companyId,
    contactId: values.contactId,
  });

  if (!parsed.success) {
    const fieldErrors: Record<string, string> = {};
    for (const issue of parsed.error.issues) {
      const rawKey = String(issue.path[0] ?? "");
      const uiKey = rawKey === "amountCents" ? "amountDollars" : rawKey;
      if (uiKey && !fieldErrors[uiKey]) {
        fieldErrors[uiKey] = issue.message;
      }
    }
    return { success: false, fieldErrors };
  }

  return { success: true, data: parsed.data };
}
