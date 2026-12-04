import { describe, expect, it } from "vitest";
import {
  addMemberSchema,
  membersResponseSchema,
  updateMemberRoleSchema,
} from "../schema";

describe("memberships schemas", () => {
  it("normalizes email and accepts valid roles in addMemberSchema", () => {
    const parsed = addMemberSchema.parse({
      email: "  Alice@Example.COM ",
      role: "MANAGER",
    });
    expect(parsed).toEqual({
      email: "alice@example.com",
      role: "MANAGER",
    });
  });

  it("rejects invalid emails and unsupported roles", () => {
    const result = addMemberSchema.safeParse({
      email: "not-an-email",
      role: "OWNER",
    });
    expect(result.success).toBe(false);
  });

  it("validates updateMemberRoleSchema and membersResponseSchema", () => {
    expect(updateMemberRoleSchema.parse({ role: "ADMIN" })).toEqual({
      role: "ADMIN",
    });
    expect(
      membersResponseSchema.parse({
        members: [
          {
            userId: "u-1",
            name: "Alice",
            email: "alice@example.com",
            role: "ADMIN",
            joinedAt: "2026-12-04T00:00:00Z",
          },
        ],
      }).members,
    ).toHaveLength(1);
  });
});
