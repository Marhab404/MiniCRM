import { z } from "zod";

export const roleSchema = z.enum(["ADMIN", "MANAGER", "MEMBER"]);

export const memberSchema = z.object({
  userId: z.string(),
  name: z.string(),
  email: z.string().email(),
  role: roleSchema,
  joinedAt: z.string(),
});

export const membersResponseSchema = z.object({
  members: z.array(memberSchema),
});

export const addMemberSchema = z.object({
  email: z
    .string()
    .trim()
    .toLowerCase()
    .email("Enter a valid email address")
    .max(254, "Email must be at most 254 characters"),
  role: roleSchema,
});

export const updateMemberRoleSchema = z.object({
  role: roleSchema,
});
