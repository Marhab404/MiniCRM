import { httpGet } from "@/core/http";
import { type Member, membersResponseSchema } from "@/modules/memberships";

export async function fetchMembers(signal?: AbortSignal): Promise<Member[]> {
  const payload = await httpGet<unknown>("/api/v1/workspaces/current/members", {
    signal,
  });
  return membersResponseSchema.parse(payload).members;
}
