import { describe, expect, it } from "vitest";
import { auditListResultSchema, auditStatusSchema } from "../schema";

describe("audit schemas", () => {
  it("accepts standardized SUCCESS, FAILURE, and DENIED statuses", () => {
    expect(auditStatusSchema.parse("SUCCESS")).toBe("SUCCESS");
    expect(auditStatusSchema.parse("FAILURE")).toBe("FAILURE");
    expect(auditStatusSchema.parse("DENIED")).toBe("DENIED");
    expect(auditStatusSchema.safeParse("PENDING").success).toBe(false);
  });

  it("validates paginated audit list responses", () => {
    const parsed = auditListResultSchema.parse({
      events: [
        {
          event_id: "11111111-1111-4111-8111-111111111111",
          tenant_id: "22222222-2222-4222-8222-222222222222",
          user_id: "33333333-3333-4333-8333-333333333333",
          role_id: "ADMIN",
          resource_id: "22222222-2222-4222-8222-222222222222",
          resource_type: "workspace",
          action: "workspace.create",
          status: "SUCCESS",
          error_code: null,
          duration_ms: 4,
          event_time: "2026-12-04T20:00:00Z",
        },
      ],
      total: 1,
      page: 1,
      pageSize: 20,
    });

    expect(parsed.events).toHaveLength(1);
    expect(parsed.events[0].action).toBe("workspace.create");
  });
});
