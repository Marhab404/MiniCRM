export type Role = "ADMIN" | "MANAGER" | "MEMBER";

export interface Member {
  userId: string;
  name: string;
  email: string;
  role: Role;
  joinedAt: string;
}

export interface AddMemberInput {
  email: string;
  role: Role;
}

export interface UpdateMemberRoleInput {
  role: Role;
}
