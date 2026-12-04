import { httpDelete, httpPatch, httpPost } from "@/core/http";
import {
  type AddMemberInput,
  type Member,
  type UpdateMemberRoleInput,
  addMemberSchema,
  memberSchema,
  updateMemberRoleSchema,
} from "@/modules/memberships";

export async function addMember(input: AddMemberInput): Promise<Member> {
  const valid = addMemberSchema.parse(input);
  const payload = await httpPost<unknown>(
    "/api/v1/workspaces/current/members",
    valid,
  );
  return memberSchema.parse(payload);
}

export async function updateMemberRole(
  userId: string,
  input: UpdateMemberRoleInput,
): Promise<Member> {
  const valid = updateMemberRoleSchema.parse(input);
  const payload = await httpPatch<unknown>(
    `/api/v1/workspaces/current/members/${encodeURIComponent(userId)}`,
    valid,
  );
  return memberSchema.parse(payload);
}

export async function removeMember(userId: string): Promise<void> {
  await httpDelete<void>(
    `/api/v1/workspaces/current/members/${encodeURIComponent(userId)}`,
  );
}
