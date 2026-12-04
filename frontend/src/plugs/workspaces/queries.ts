import { ApiError } from "@/core/errors";
import { httpGet } from "@/core/http";
import {
  type Workspace,
  workspaceListSchema,
  workspaceSchema,
} from "@/modules/workspaces";

export async function fetchWorkspaces(
  signal?: AbortSignal,
): Promise<Workspace[]> {
  const payload = await httpGet<unknown>("/api/v1/workspaces", { signal });
  return workspaceListSchema.parse(payload).workspaces;
}

export async function fetchCurrentWorkspace(
  signal?: AbortSignal,
): Promise<Workspace | null> {
  try {
    const payload = await httpGet<unknown>("/api/v1/workspaces/current", {
      signal,
    });
    return workspaceSchema.parse(payload);
  } catch (error) {
    if (
      error instanceof ApiError &&
      (error.status === 400 || error.status === 401 || error.status === 403)
    ) {
      return null;
    }
    throw error;
  }
}
