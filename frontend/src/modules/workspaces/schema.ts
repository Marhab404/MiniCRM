import { z } from "zod";

const SLUG_REGEX = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

export const workspaceRoleSchema = z.enum(["ADMIN", "MANAGER", "MEMBER"]);

export const workspaceSchema = z.object({
  id: z.string().min(1),
  name: z.string().min(1),
  slug: z.string().min(1),
  role: workspaceRoleSchema,
  createdAt: z.string().min(1),
});

export const workspaceListSchema = z.object({
  workspaces: z.array(workspaceSchema),
});

export const createWorkspaceSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Workspace name is required")
    .max(100, "Workspace name must be at most 100 characters"),
  slug: z
    .string()
    .trim()
    .toLowerCase()
    .min(2, "Slug must be at least 2 characters")
    .max(63, "Slug must be at most 63 characters")
    .regex(
      SLUG_REGEX,
      "Slug must contain only lowercase letters, numbers, and hyphens",
    ),
});

export const updateWorkspaceSchema = createWorkspaceSchema;
