export type WorkspaceRole = "ADMIN" | "MANAGER" | "MEMBER";

export interface Workspace {
  id: string;
  name: string;
  slug: string;
  role: WorkspaceRole;
  createdAt: string;
}

export interface CreateWorkspaceInput {
  name: string;
  slug: string;
}

export interface UpdateWorkspaceInput {
  name: string;
  slug: string;
}
