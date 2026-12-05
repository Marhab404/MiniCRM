import { describe, expect, it } from "vitest";
import { contactInputSchema, contactListResultSchema } from "../schema";

describe("contacts schemas", () => {
  it("normalizes and validates valid contact input with optional companyId", () => {
    const parsed = contactInputSchema.parse({
      companyId: "11111111-1111-4111-8111-111111111111",
      firstName: "  Ada ",
      lastName: " Lovelace ",
      email: "  Ada@Example.COM ",
      phone: " +1-555-0199 ",
      jobTitle: " CTO ",
    });

    expect(parsed).toEqual({
      companyId: "11111111-1111-4111-8111-111111111111",
      firstName: "Ada",
      lastName: "Lovelace",
      email: "ada@example.com",
      phone: "+1-555-0199",
      jobTitle: "CTO",
    });
  });

  it("rejects missing required names, malformed email, or bad companyId", () => {
    const res = contactInputSchema.safeParse({
      companyId: "not-uuid",
      firstName: "",
      lastName: "   ",
      email: "bad",
      phone: "",
      jobTitle: "",
    });
    expect(res.success).toBe(false);
  });

  it("validates paginated contact list responses", () => {
    const res = contactListResultSchema.parse({
      contacts: [
        {
          id: "ct-1",
          tenantId: "t-1",
          companyId: "",
          companyName: "",
          firstName: "Ada",
          lastName: "Lovelace",
          email: "ada@example.com",
          phone: "",
          jobTitle: "CTO",
          createdAt: "2026-12-04T21:00:00Z",
          updatedAt: "2026-12-04T21:00:00Z",
        },
      ],
      total: 1,
      page: 1,
      pageSize: 20,
    });
    expect(res.contacts).toHaveLength(1);
  });
});
