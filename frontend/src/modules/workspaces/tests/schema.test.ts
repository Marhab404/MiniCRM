import { describe, expect, it } from "vitest";
import { createWorkspaceSchema, updateWorkspaceSchema } from "../schema";

describe("workspace schemas", () => {
  it("normalizes and validates workspace slug", () => {
    const parsed = createWorkspaceSchema.parse({
      name: "Acme Corp",
      slug: "ACME-Corp",
    });
    expect(parsed.slug).toBe("acme-corp");
  });

  it("rejects invalid workspace slug", () => {
    expect(() =>
      updateWorkspaceSchema.parse({
        name: "Acme",
        slug: "invalid slug!",
      }),
    ).toThrow();
  });
});
