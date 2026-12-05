import { describe, expect, it } from "vitest";
import { parseDollarsToCents, validateDealFormValues } from "../schema";
import { formatCurrencyCents } from "../types";

describe("deals schema and currency helpers", () => {
  it("parses dollar amounts to exact integer cents", () => {
    expect(parseDollarsToCents("")).toBe(0);
    expect(parseDollarsToCents("0")).toBe(0);
    expect(parseDollarsToCents("19.99")).toBe(1999);
    expect(parseDollarsToCents("5000.5")).toBe(500050);
    expect(parseDollarsToCents("-10.00")).toBeNull();
    expect(parseDollarsToCents("12.345")).toBeNull();
    expect(parseDollarsToCents("abc")).toBeNull();
    expect(formatCurrencyCents(500050)).toBe("$5,000.50");
  });

  it("enforces WON deals must have amount > 0", () => {
    const invalid = validateDealFormValues({
      title: "Enterprise Expansion",
      stage: "WON",
      amountDollars: "0.00",
      expectedCloseDate: "",
      assignedToUserId: "",
      companyId: "",
      contactId: "",
    });
    expect(invalid.success).toBe(false);
    if (!invalid.success) {
      expect(invalid.fieldErrors.amountDollars).toMatch(/greater than zero/i);
    }

    const valid = validateDealFormValues({
      title: "  Enterprise Expansion  ",
      stage: "WON",
      amountDollars: "2500.25",
      expectedCloseDate: "2026-12-31",
      assignedToUserId: "11111111-1111-4111-8111-111111111111",
      companyId: "22222222-2222-4222-8222-222222222222",
      contactId: "33333333-3333-4333-8333-333333333333",
    });
    expect(valid.success).toBe(true);
    if (valid.success) {
      expect(valid.data.title).toBe("Enterprise Expansion");
      expect(valid.data.amountCents).toBe(250025);
    }
  });
});
