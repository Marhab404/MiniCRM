import { httpPatch, httpPost } from "@/core/http";
import {
  type CreateWorkspaceInput,
  type UpdateWorkspaceInput,
  type Workspace,
  createWorkspaceSchema,
  updateWorkspaceSchema,
  workspaceSchema,
} from "@/modules/workspaces";

export async function createWorkspace(
  input: CreateWorkspaceInput,
): Promise<Workspace> {
  const valid = createWorkspaceSchema.parse(input);
  const payload = await httpPost<unknown>("/api/v1/workspaces", valid);
  return workspaceSchema.parse(payload);
}

export async function switchWorkspace(tenantId: string): Promise<Workspace> {
  const payload = await httpPost<unknown>("/api/v1/workspaces/switch", {
    tenantId,
  });
  return workspaceSchema.parse(payload);
}

export async function updateCurrentWorkspace(
  input: UpdateWorkspaceInput,
): Promise<Workspace> {
  const valid = updateWorkspaceSchema.parse(input);
  const payload = await httpPatch<unknown>("/api/v1/workspaces/current", valid);
  return workspaceSchema.parse(payload);
}
