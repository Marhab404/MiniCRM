import { describe, expect, it } from "vitest";
import { companyInputSchema, companyListResultSchema } from "../schema";

describe("companies schemas", () => {
  it("normalizes and validates valid company input", () => {
    const parsed = companyInputSchema.parse({
      name: "  Acme Corporation  ",
      industry: " Software ",
      website: "https://acme.example.com",
      email: "  Sales@Acme.Example.com ",
      phone: " +1-555-0100 ",
      address: " 100 Market St ",
    });

    expect(parsed).toEqual({
      name: "Acme Corporation",
      industry: "Software",
      website: "https://acme.example.com",
      email: "sales@acme.example.com",
      phone: "+1-555-0100",
      address: "100 Market St",
    });
  });

  it("rejects empty name, invalid website, and invalid email", () => {
    const res = companyInputSchema.safeParse({
      name: "   ",
      industry: "",
      website: "ftp://invalid.local",
      email: "bad-email",
      phone: "",
      address: "",
    });
    expect(res.success).toBe(false);
  });

  it("validates paginated company list response", () => {
    const list = companyListResultSchema.parse({
      companies: [
        {
          id: "c-1",
          tenantId: "t-1",
          name: "Acme Corporation",
          industry: "Software",
          website: "https://acme.example.com",
          email: "sales@acme.example.com",
          phone: "+1-555-0100",
          address: "100 Market St",
          createdAt: "2026-12-04T21:00:00Z",
          updatedAt: "2026-12-04T21:00:00Z",
        },
      ],
      total: 1,
      page: 1,
      pageSize: 20,
    });
    expect(list.companies).toHaveLength(1);
  });
});
